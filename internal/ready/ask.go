package ready

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/seed"
)

// Prefixes of the IDs of the questions to the dev about the users. The answers of data and users are kept in the
// recipe; the ones of password never are.
const (
	DataQuestion     = "data."
	UsersQuestion    = "users."
	PasswordQuestion = "password."
)

// PasswordVariable is the variable of the environment of bunji that holds the password of the user that the dev gave
// for a role, so that it is not asked again: a password is never written in the recipe, as the API key is not.
func PasswordVariable(role string) string {
	return "BUNJI_USER_PASSWORD_" + notInName.ReplaceAllString(strings.ToUpper(role), "_")
}

// Answers keeps the answers of the dev; the recipe is one.
type Answers interface {
	// Saved returns the answers kept so far, by question ID.
	Saved() map[string]string
	// Save keeps one answer; an answer of PasswordQuestion is refused.
	Save(id, answer string) error
}

// Dev is somebody in front of the run, asked when neither Bunji nor the model leave every user in: at most how the
// data is loaded and with which user each role enters. Without an Asker only the answers already kept are used.
type Dev struct {
	// Asker asks the questions; nil asks nothing.
	Asker execution.Asker
	// Answers keeps the answers; nil keeps nothing.
	Answers Answers
	// Getenv reads the environment of bunji, for the passwords; nil reads nothing.
	Getenv func(string) string
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
}

// Help asks the dev, or uses what the dev answered before, for the logins of out that fail, and checks again. What
// changes the data is kept as a Command, so that it is repeated when the system is built again.
func (d Dev) Help(ctx context.Context, task Task, box Containers, checker Checker, out *Outcome) error {
	if len(failed(out.Logins)) == 0 {
		return nil
	}
	changed, err := d.loadData(ctx, task, box, out)
	if err != nil {
		return err
	}
	if changed {
		if err := d.check(ctx, checker, out); err != nil || len(failed(out.Logins)) == 0 {
			return err
		}
	}
	changed, err = d.users(ctx, task, out)
	if err != nil || !changed {
		return err
	}
	return d.check(ctx, checker, out)
}

func (d Dev) check(ctx context.Context, checker Checker, out *Outcome) error {
	logins, err := checker.Check(ctx, out.Users)
	if err != nil {
		return fmt.Errorf("ready: check the logins: %w", err)
	}
	out.Logins = logins
	return nil
}

// loadData runs the command that loads the data of the application, as the dev says, and reports whether it ran.
func (d Dev) loadData(ctx context.Context, task Task, box Containers, out *Outcome) (bool, error) {
	if box == nil {
		return false, nil // only a closed sandbox runs a command
	}
	q := cascade.Question{ID: DataQuestion + task.App, Kind: cascade.KindData, Component: task.App,
		Subject: task.App, Error: firstError(out.Logins)}
	command, err := d.answer(ctx, q)
	if err != nil || command == "" {
		return false, err
	}
	if _, err := box.Exec(ctx, task.App, credentials(out.Users), "sh", "-c", command); err != nil {
		d.logger().WarnContext(ctx, "the command of the dev that loads the data failed", "error", err)
		return false, nil
	}
	out.Commands = append(out.Commands, Command{Component: task.App, Command: command,
		Why: "the dev said how the data is loaded"})
	return true, nil
}

// users takes, for each role whose login fails, the login that the dev gives and its password, and reports whether
// some changed.
func (d Dev) users(ctx context.Context, task Task, out *Outcome) (bool, error) {
	changed := false
	var roles []string
	for _, l := range failed(out.Logins) {
		if slices.Contains(roles, l.Role) {
			continue
		}
		roles = append(roles, l.Role)
		login, err := d.answer(ctx, cascade.Question{ID: UsersQuestion + l.Role, Kind: cascade.KindUsers,
			Component: task.App, Subject: l.Role, Error: l.Error})
		if err != nil || login == "" {
			return changed, err
		}
		password, err := d.password(ctx, task, l)
		if err != nil || password == "" {
			return changed, err
		}
		i := slices.IndexFunc(out.Users, func(u seed.UserRecord) bool { return u.Role == l.Role })
		if i < 0 {
			continue
		}
		out.Users[i].Login, out.Users[i].Password, changed = login, password, true
	}
	return changed, nil
}

// password reads the password of a role from the environment of bunji, or asks it, and never keeps it.
func (d Dev) password(ctx context.Context, task Task, l explore.Login) (string, error) {
	name := PasswordVariable(l.Role)
	if d.Getenv != nil {
		if p := d.Getenv(name); p != "" {
			return p, nil
		}
	}
	if d.Asker == nil {
		return "", nil
	}
	answer, err := d.Asker.Ask(ctx, cascade.Question{ID: PasswordQuestion + l.Role, Kind: cascade.KindPassword,
		Component: task.App, Subject: l.Role, Error: name})
	if errors.Is(err, execution.ErrNeedsAnswer) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ready: ask %s: %w", PasswordQuestion+l.Role, err)
	}
	return strings.TrimSpace(answer), nil
}

// answer returns the kept answer of q, or asks it and keeps it. A question without an answer, or declined, gives "".
func (d Dev) answer(ctx context.Context, q cascade.Question) (string, error) {
	var saved map[string]string
	if d.Answers != nil {
		saved = d.Answers.Saved()
	}
	if a, ok := saved[q.ID]; ok {
		return declined(a), nil
	}
	if d.Asker == nil {
		return "", nil
	}
	a, err := d.Asker.Ask(ctx, q)
	if errors.Is(err, execution.ErrNeedsAnswer) {
		return "", nil // nobody answered: the run goes on, as with the agent
	}
	if err != nil {
		return "", fmt.Errorf("ready: ask %s: %w", q.ID, err)
	}
	a = strings.TrimSpace(a)
	if d.Answers != nil {
		if err := d.Answers.Save(q.ID, cmp.Or(a, cascade.NoAnswer)); err != nil {
			return "", fmt.Errorf("ready: keep the answer %s: %w", q.ID, err)
		}
	}
	return declined(a), nil
}

func declined(a string) string {
	if a == cascade.NoAnswer {
		return ""
	}
	return a
}

func firstError(logins []explore.Login) string {
	for _, l := range failed(logins) {
		return l.Role + ": " + l.Error
	}
	return ""
}

func (d Dev) logger() *slog.Logger {
	if d.Logger == nil {
		return slog.New(slog.DiscardHandler)
	}
	return d.Logger
}
