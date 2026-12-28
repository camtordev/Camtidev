package seed

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/seed/synth"
	"github.com/camtordev/bunji/internal/workbench"
)

// Preparer is the Seeder that runs commands inside the web component.
type Preparer struct {
	deps Deps
}

var _ Seeder = (*Preparer)(nil)

// Prepare runs the seed commands, then creates the test users.
func (p *Preparer) Prepare(ctx context.Context, in Input) (*Report, error) {
	rep := &Report{Source: "adapter"}
	ad, known := adapters[in.System.WebFramework()]
	commands := in.Commands
	if len(commands) > 0 {
		rep.Source = "config"
	} else if known {
		commands = ad.commands(in.SrcDir)
	} else {
		commands = npmSeed(in.SrcDir)
	}
	// The migrations come first and are replaced, like the seeders, by the commands of config.yml (CA-DAT-02.2).
	if len(in.Commands) == 0 && known && ad.migrate != "" {
		if err := p.migrate(ctx, in, ad, rep); err != nil {
			return rep, err
		}
		p.readSchema(ctx, in, rep)
	}
	if len(in.Commands) == 0 && !known {
		if err := p.migratePrisma(ctx, in, rep); err != nil {
			return rep, err
		}
	}
	p.createSchema(ctx, in, rep)
	first := !createTables(commands)
	if first {
		p.loadDump(ctx, in, rep)
	}
	if err := p.runCommands(ctx, in, commands, rep); err != nil {
		return rep, err
	}
	if !first {
		p.loadDump(ctx, in, rep)
	}
	if err := p.synthesize(ctx, in, rep); err != nil {
		return rep, err
	}
	p.loginProviders(ctx, in)
	if err := p.createUsers(ctx, in, ad, known, rep); err != nil {
		return rep, err
	}
	p.ownRows(ctx, in, rep)
	p.readSQLiteSchema(ctx, in, rep)
	return rep, nil
}

// ownRows gives the test users some of the generated rows, so their pages are not empty.
func (p *Preparer) ownRows(ctx context.Context, in Input, rep *Report) {
	if rep.Synthetic == nil || len(rep.Synthetic.Tables) == 0 {
		return
	}
	cfg, ok := filledDatabase(ctx, in, rep)
	if !ok {
		return
	}
	var logins []string
	cfg.RoleOf = map[string]string{}
	for _, u := range rep.Users {
		logins, cfg.RoleOf[u.Login] = append(logins, u.Login), u.Role
	}
	cfg.Single = singleTable(in.SrcDir)
	tables, err := synth.Own(ctx, cfg, rep.Synthetic.Tables, logins)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "the test users have no rows of their own", "error", err)
		return
	}
	p.deps.Logger.InfoContext(ctx, "rows of the test users", "tables", tables)
}

func (p *Preparer) runCommands(ctx context.Context, in Input, commands []string, rep *Report) error {
	for _, c := range commands {
		p.deps.Logger.InfoContext(ctx, "seed command", "command", c)
		out, err := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", fromFolder(in.System, c))
		if err != nil {
			out, err = p.recoverCommand(ctx, in, c, out, err)
		}
		if err != nil {
			out, err = p.seedAgain(ctx, in, c, out, err)
		}
		run := CommandRun{Command: c, OK: err == nil, seeds: true}
		if err == nil {
			rep.Commands = append(rep.Commands, run)
			continue
		}
		run.Error, run.Cause = lastLine(out, err), workbench.Digest(out)
		rep.Commands = append(rep.Commands, run)
		if cerr := p.offerContinue(ctx, in, run, rep); cerr != nil {
			return cerr
		}
		break
	}
	return nil
}

// notFound is what a shell says of a program that is not in its path.
var notFound = regexp.MustCompile(`(?m)^sh: (?:(?:line )?\d+: )?\S+: (?:command )?not found`)

// ownPrograms puts first the programs that a project brings: the instructions of the author name them alone ("rails
// db:prepare"), as they run in a computer that has them installed (FitPlan).
const ownPrograms = `PATH="$PWD/bin:$PWD/node_modules/.bin:$PWD/vendor/bin:/app/.venv/bin:$PATH"; `

// takenValue matches the error of a value that must be unique and is there already.
var takenValue = regexp.MustCompile(`(?i)unique constraint|duplicate entry|SQLSTATE\[23505\]`)

// maxSeedRetries is how many times a seeder with random data is tried again.
const maxSeedRetries = 2

// seedAgain repeats a command of Laravel that stopped at a repeated value, on empty tables: the factories invent their
// data, and two rows get the same name now and then (ordering). It returns the result of the last one.
func (p *Preparer) seedAgain(ctx context.Context, in Input, command, out string, err error) (string, error) {
	if notFound.MatchString(out) {
		return in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c",
			ownPrograms+fromFolder(in.System, command))
	}
	for try := 0; try < maxSeedRetries && err != nil; try++ {
		if in.System.WebFramework() != "laravel" || !takenValue.MatchString(out) {
			return out, err
		}
		p.deps.Logger.InfoContext(ctx, "the seeder repeated a value, trying again on empty tables", "command", command)
		if _, ferr := in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c",
			fromFolder(in.System, "php artisan migrate:fresh --force")); ferr != nil {
			return out, err
		}
		out, err = in.System.Exec(ctx, in.System.WebComponent(), nil, "sh", "-c", fromFolder(in.System, command))
	}
	return out, err
}

// offerContinue reports the failed seeder and offers to continue (CA-DAT-02.3). With nobody to answer, it goes on when
// Bunji can fill the tables itself, and the report says it (D-24): the broken seeder of a project must not cost its
// whole analysis.
func (p *Preparer) offerContinue(ctx context.Context, in Input, run CommandRun, rep *Report) error {
	q := execution.Question{ID: ContinueID, Kind: cascade.KindChoice, Component: in.System.WebComponent(),
		Subject: run.Command, Error: run.Error, Options: []string{AnswerContinue, AnswerStop}}
	rep.Questions = append(rep.Questions, q)
	answer, ok := in.Answers[ContinueID]
	if !ok {
		asker := in.Asker
		if asker == nil {
			asker = cascade.NonInteractive{}
		}
		var err error
		answer, err = asker.Ask(ctx, q)
		if errors.Is(err, execution.ErrNeedsAnswer) && in.Synthetic != nil {
			p.deps.Logger.WarnContext(ctx, "a seeder failed, going on with generated data", "command", run.Command,
				"error", run.Error)
			answer, err = AnswerContinue, nil
		}
		if err != nil {
			return errors.Join(fmt.Errorf("%w: %s: %s", ErrSeedFailed, run.Command, run.Error), err)
		}
	}
	if strings.TrimSpace(answer) != AnswerContinue {
		return fmt.Errorf("%w: %s: %s", ErrSeedFailed, run.Command, run.Error)
	}
	rep.Continued = true
	rep.Warnings = append(rep.Warnings, "seeder failed, continued without its data: "+run.Command)
	return nil
}

// createUsers creates one user per declared user of each role (CA-DAT-04.1); an empty password is
// generated and recorded (CA-DAT-04.3).
func (p *Preparer) createUsers(ctx context.Context, in Input, ad adapter, known bool, rep *Report) error {
	for _, role := range in.Roles {
		for _, u := range role.Users {
			rec, err := p.userRecord(role.Name, u.Login, u.Password)
			if err != nil {
				return err
			}
			if !known {
				p.unknownUser(ctx, in, rec, rep)
				rep.Users = append(rep.Users, rec)
				continue
			}
			if err := p.knownUser(ctx, in, ad, rec, rep); err != nil {
				return err
			}
			rep.Users = append(rep.Users, rec)
		}
	}
	return nil
}

// knownUser creates a user with the command of its framework. A project that keeps its users in a model of its own gets
// it there too.
func (p *Preparer) knownUser(ctx context.Context, in Input, ad adapter, u UserRecord, rep *Report) error {
	if err := p.createUser(ctx, in.System, ad, u); err != nil {
		// The commands of the dev may have created the user in their own way.
		if !ad.optionalUser && len(in.Commands) == 0 {
			return err
		}
		rep.Warnings = append(rep.Warnings, err.Error())
		return nil
	}
	p.giveRole(ctx, in, rep, u)
	if in.System.WebFramework() == "django" && hasOwnUsers(in.SrcDir) {
		p.takeUser(ctx, in, rep, u, len(rep.Users))
	}
	return nil
}

// unknownUser reports a user of a framework without a mechanism to create it. When the project brought its data, its
// users came with it: there is nothing to create, and only a password that nobody declared is missing.
func (p *Preparer) unknownUser(ctx context.Context, in Input, u UserRecord, rep *Report) {
	switch {
	case rep.made[u.Login]:
	case p.takeUser(ctx, in, rep, u, len(rep.Users)):
	case !rep.hasProjectData():
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("no user mechanism for framework %q: create %s (%s)",
			in.System.WebFramework(),
			u.Login, u.Role))
	case u.Generated:
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("%s (%s) must be a user of the data of the project: declare "+
			"its password", u.Login, u.Role))
	default:
		p.deps.Logger.InfoContext(ctx, "test user taken from the data of the project", "role", u.Role, "login", u.Login)
	}
}

// hasProjectData reports whether the commands or the SQL files of the project left data.
func (r *Report) hasProjectData() bool {
	return r.Dump != nil && r.Dump.Tables > 0 ||
		slices.ContainsFunc(r.Commands, func(c CommandRun) bool { return c.OK && c.seeds })
}

// userRecord returns the record of a test user, with a generated password when it has none.
func (p *Preparer) userRecord(role, login, password string) (UserRecord, error) {
	rec := UserRecord{Role: role, Login: login, Password: password}
	if password != "" {
		return rec, nil
	}
	pw, err := p.password()
	rec.Password, rec.Generated = pw, true
	return rec, err
}

// noTinker matches what artisan says when Tinker, or its option, is not there.
var noTinker = regexp.MustCompile(`"--execute" option does not exist|Command "tinker" is not defined`)

func (p *Preparer) createUser(ctx context.Context, sys System, ad adapter, u UserRecord) error {
	name, _, _ := strings.Cut(u.Login, "@")
	env := map[string]string{"BUNJI_LOGIN": u.Login, "BUNJI_PASSWORD": u.Password, "BUNJI_ROLE": u.Role,
		"BUNJI_NAME": name}
	out, err := sys.Exec(ctx, sys.WebComponent(), env, ad.userCommand...)
	if err != nil && ad.withoutTinker != nil && noTinker.MatchString(out) {
		out, err = sys.Exec(ctx, sys.WebComponent(), env, ad.withoutTinker...)
	}
	if err != nil || !strings.Contains(out, "bunji-user-ok") {
		return fmt.Errorf("%w: %s (%s): %s", ErrUserFailed, u.Login, u.Role, lastLine(out, err))
	}
	p.deps.Logger.InfoContext(ctx, "test user created", "role", u.Role, "login", u.Login)
	return nil
}

func (p *Preparer) password() (string, error) {
	buf := make([]byte, 12)
	if _, err := io.ReadFull(p.deps.Random, buf); err != nil {
		return "", fmt.Errorf("seed: random password: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// lastLine returns the line of out that explains a failure, the last non-empty one except in Laravel, or the error.
func lastLine(out string, err error) string {
	if msg := cascade.LaravelMessage(out); msg != "" {
		return msg
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "sandbox:") {
			return l
		}
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// readSchema keeps the schema the migrations left; failing to read it is a warning, not a stop.
func (p *Preparer) readSchema(ctx context.Context, in Input, rep *Report) {
	if in.Database == nil {
		return
	}
	s, err := introspect(ctx, in.System, *in.Database)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "schema not read", "error", err)
		rep.Warnings = append(rep.Warnings, err.Error())
		return
	}
	rep.Schema = &s
}

// readSQLiteSchema keeps the schema of the SQLite file that was filled, which no service can be asked for.
func (p *Preparer) readSQLiteSchema(ctx context.Context, in Input, rep *Report) {
	if rep.Schema != nil || rep.SQLite == nil {
		return
	}
	cfg, ok := filledDatabase(ctx, in, rep)
	if !ok {
		return
	}
	read, err := synth.Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "schema not read", "error", err)
		return
	}
	rep.Schema = schemaOf(read)
}

// schemaOf turns the schema of the generator into the one of the report.
func schemaOf(read synth.Schema) *Schema {
	s := &Schema{Tables: []Table{}}
	for _, t := range read.Tables {
		out := Table{Name: t.Name}
		for _, c := range t.Columns {
			col := Column{Name: c.Name, Type: c.Type, Nullable: c.Nullable}
			switch only := []string{c.Name}; {
			case slices.Contains(t.PK, c.Name):
				col.Key = keyPrimary
			case slices.ContainsFunc(t.Uniques, func(group []string) bool { return slices.Equal(group, only) }):
				col.Key = keyUnique
			}
			out.Columns = append(out.Columns, col)
		}
		s.Tables = append(s.Tables, out)
	}
	return s
}

// located is a system that knows which folder of the project its web component is.
type located interface {
	WebFolder() string
}

// fromFolder returns a command of the dev as the container has to run it. The dev writes "cd backend && ..." from the
// root of the project, and that folder is already the root of the container.
func fromFolder(sys System, command string) string {
	at, ok := sys.(located)
	if !ok || at.WebFolder() == "" {
		return command
	}
	for _, cd := range []string{"cd " + at.WebFolder(), "cd ./" + at.WebFolder(), "cd " + at.WebFolder() + "/"} {
		for _, then := range []string{" && ", "; "} {
			if rest, found := strings.CutPrefix(strings.TrimSpace(command), cd+then); found {
				return rest
			}
		}
	}
	return command
}
