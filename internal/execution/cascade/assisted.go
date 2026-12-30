package cascade

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/workbench"
)

// railpack builds and starts rc, going through the repair agent and the assisted flow until the
// system starts, a question has no answer or the same question would be asked twice.
func (c Cascade) railpack(ctx context.Context, in Input, rc recipe.Recipe, res *Result) error {
	repairOff := false
	retry := era{needed: withUsualExtensions(&rc)}
	var same sameStarts
	for {
		err := c.start(ctx, in, rc, string(recipe.MethodRailpack), res)
		if err == nil {
			return c.improve(ctx, in, res)
		}
		f, ok := repairable(err)
		if !ok {
			return err
		}
		if python2.MatchString(f.Log) {
			return fmt.Errorf("%w: %w: %w", ErrNotStarted, ErrPython2, f)
		}
		before := rc.Clone()
		f, again := c.correct(ctx, in, &rc, f, &retry)
		if again && same.allow(ctx, c, before, rc) {
			continue
		}
		rc, f = c.Guide.Undo(in.Target.Project, rc, f)
		again, err = c.repair(WithTarget(ctx, in.Target), &rc, f, res, &repairOff)
		if err != nil {
			return err
		}
		if again && same.allow(ctx, c, before, rc) {
			continue
		}
		q, ok := questionFor(f, rc, in.Target)
		if _, asked := rc.Answers[q.ID]; !ok || asked {
			return fmt.Errorf("%w: %w", ErrNotStarted, f)
		}
		if err := c.ask(ctx, &rc, q, res); err != nil {
			return errors.Join(err, fmt.Errorf("%w: %w", ErrNotStarted, f))
		}
	}
}

// correct changes rc by what the failure says without a doubt, and returns the failure to go on from and whether to try
// again.
func (c Cascade) correct(ctx context.Context, in Input, rc *recipe.Recipe, f *sandbox.Failure, retry *era) (
	*sandbox.Failure, bool) {
	f = blame(*rc, f)
	if c.onlyNeededExtensions(ctx, rc, f, retry) || c.anotherPatch(ctx, rc, f) ||
		c.allowNewer(ctx, rc, f) || c.plainPip(ctx, rc, f) || c.asFrozen(ctx, in.Target.SrcDir, rc, f) {
		return f, true
	}
	f = retry.undo(rc, f)
	return f, c.adjustAll(ctx, in, rc, f, retry)
}

// adjust corrects by itself, each thing once, what the failure says without a doubt.
func (c Cascade) adjust(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	return c.usePort(ctx, rc, f) || c.leaveMigrations(ctx, rc, f.Log) || c.useOlderDatabase(ctx, rc, f.Log) ||
		c.completePHP(ctx, rc, f.Component, f.Log) || c.adjustJava(ctx, rc, f) ||
		c.giveEnvFile(ctx, rc, f) || c.makeFolder(ctx, rc, f) || c.dropIdle(ctx, rc, f)
}

// endedBadly matches a container that ended with an error, in the words of docker compose.
var endedBadly = regexp.MustCompile(`container \S+?-([a-z0-9][\w.-]*)-\d+ exited \([1-9]\d*\)`)

// blame gives the failure of the gateway to the component behind it that stopped, or to the only one: the gateway is
// what does not answer then.
func blame(rc recipe.Recipe, f *sandbox.Failure) *sandbox.Failure {
	if f.Component != recipe.GatewayName {
		return f
	}
	i := -1
	if len(rc.Components) == 1 {
		i = 0
	} else if f.Err != nil {
		if m := endedBadly.FindStringSubmatch(f.Err.Error()); m != nil {
			i = namedBy(m[1], rc.Components)
		}
	}
	if i < 0 {
		return f
	}
	of := *f
	of.Component = rc.Components[i].Name
	return &of
}

// missingTable matches the failures of a database without the tables of the application.
var missingTable = regexp.MustCompile(`ER_NO_SUCH_TABLE|Table '[^'\n]+' doesn't exist|` +
	`relation "[^"\n]+" does not exist`)

// loadTables loads the SQL files of the project before the application starts, once, when it stops without its tables.
func (c Cascade) loadTables(ctx context.Context, in Input, rc *recipe.Recipe, f *sandbox.Failure) bool {
	if f.Stage != sandbox.StageStart || !missingTable.MatchString(f.Log) ||
		!sandbox.WithProjectSQL(rc, in.Target.SrcDir) {
		return false
	}
	c.logger().InfoContext(ctx, "loading the SQL files of the project before it starts")
	return true
}

// usePort gives a component the port where it was found listening, once: the next start uses it, without the agent.
func (c Cascade) usePort(ctx context.Context, rc *recipe.Recipe, err error) bool {
	var wrong *sandbox.WrongPort
	if !errors.As(err, &wrong) {
		return false
	}
	for i := range rc.Components {
		if x := &rc.Components[i]; x.Name == wrong.Component && x.Port == wrong.Expected {
			if wrong.Own {
				if !sandbox.CanListenAll(x.Language) || x.Env[sandbox.ListenEnv] != "" {
					return false
				}
				setVar(&x.Env, sandbox.ListenEnv, "1")
			}
			c.logger().InfoContext(ctx, "the component listens on another port", "component", x.Name,
				"expected", wrong.Expected, "actual", wrong.Actual)
			x.Port = wrong.Actual
			return true
		}
	}
	return false
}

// ask asks q, records the answer in the recipe (CA-EJE-04.2) and applies it.
func (c Cascade) ask(ctx context.Context, rc *recipe.Recipe, q Question, res *Result) error {
	res.Questions = append(res.Questions, q)
	answer, err := c.asker().Ask(ctx, q)
	if err != nil {
		return fmt.Errorf("cascade: ask %s: %w", q.ID, err)
	}
	if rc.Answers == nil {
		rc.Answers = map[string]string{}
	}
	rc.Answers[q.ID] = answer
	if strings.TrimSpace(answer) == NoAnswer {
		return fmt.Errorf("%w: %s", errDeclined, q.ID)
	}
	return apply(rc, q, answer)
}

// reapply applies the answers saved in the recipe to a fresh draft, then asks about the variables
// that point to a local service no dependency declares (P1-H01).
func (c Cascade) reapply(ctx context.Context, rc *recipe.Recipe, rep Report, in Input, res *Result) error {
	for _, id := range slices.Sorted(maps.Keys(rc.Answers)) {
		q, ok := questionFromID(id)
		if !ok {
			continue
		}
		if err := apply(rc, q, rc.Answers[id]); err != nil {
			return err
		}
	}
	for _, h := range rep.ServiceHints {
		id := "service." + h.Variable
		if _, set := in.Target.Config[h.Variable]; set {
			continue
		}
		if _, answered := rc.Answers[id]; answered {
			continue
		}
		if strings.HasPrefix(h.Default, "redis://") && sandbox.HasRedis(*rc) {
			continue // the sandbox already has it
		}
		if ownAddress(*rc, h) {
			continue
		}
		q := Question{ID: id, Kind: KindService, Subject: h.Variable, Error: h.Default + " (" + h.File + ")"}
		// A declined service question starts the system without the service.
		if err := c.ask(ctx, rc, q, res); err != nil && !errors.Is(err, errDeclined) {
			return err
		}
	}
	return nil
}

// questionFromID rebuilds the question of a saved answer from its ID.
func questionFromID(id string) (Question, bool) {
	prefix, rest, ok := strings.Cut(id, ".")
	if !ok {
		return Question{}, false
	}
	kinds := map[string]Kind{"env": KindVariable, "build": KindBuildVariable, "version": KindVersion,
		"command": KindCommand, "service": KindService}
	kind, ok := kinds[prefix]
	if !ok {
		return Question{}, false
	}
	q := Question{ID: id, Kind: kind, Subject: rest}
	if kind != KindVariable && kind != KindService {
		q.Component = rest
	}
	return q, true
}

// errDeclined reports a question answered with NoAnswer.
var errDeclined = errors.New("cascade: question declined")

var versionError = regexp.MustCompile(`(?i)requires (php|node|java)\b`)

// questionFor returns the question that can unblock failure f, when there is one.
func questionFor(f *sandbox.Failure, rc recipe.Recipe, t sandbox.Target) (Question, bool) {
	comp, ok := rc.Component(f.Component)
	if !ok {
		return Question{}, false
	}
	line := errorLine(f.Log)
	switch f.Stage {
	case sandbox.StageStart:
		if v, l, found := missingVariable(f.Log, comp, rc, t); found {
			return Question{ID: "env." + v, Kind: KindVariable, Component: comp.Name, Subject: v, Error: l}, true
		}
		if startProblem.MatchString(f.Log) {
			// How it starts: the first of the questions to the dev when nothing else worked.
			return Question{ID: "command." + comp.Name, Kind: KindCommand, Component: comp.Name, Subject: comp.Name,
				Error: lineWith(f.Log, startProblem.FindString(f.Log))}, true
		}
	case sandbox.StagePrepare:
		if strings.Contains(strings.ToLower(f.Log), "start command") {
			return Question{ID: "command." + comp.Name, Kind: KindCommand, Component: comp.Name, Subject: comp.Name,
				Error: line}, true
		}
	case sandbox.StageBuild:
		if m := versionError.FindStringSubmatch(f.Log); m != nil {
			return Question{ID: "version." + comp.Name, Kind: KindVersion, Component: comp.Name,
				Subject: strings.ToLower(m[1]), Error: lineWith(f.Log, m[0])}, true
		}
	}
	return Question{ID: "build." + comp.Name, Kind: KindBuildVariable, Component: comp.Name, Subject: comp.Name,
		Error: line}, true
}

// missingVariable finds a variable of .env.example, or required by the code, still without value that the logs name.
func missingVariable(log string, comp recipe.Component, rc recipe.Recipe, t sandbox.Target) (string, string, bool) {
	example, err := sandbox.ReadExample(t.SrcDir, comp.Path)
	if err != nil {
		return "", "", false
	}
	required, err := sandbox.RequiredVars(t.SrcDir, comp.Path)
	if err != nil {
		return "", "", false
	}
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Example: example, Required: required,
		Language: comp.Language, Port: comp.Port,
		Recipe: rc, Config: t.Config, Component: comp.Env}, zeros{})
	if err != nil {
		return "", "", false
	}
	for _, v := range env.Missing {
		if regexp.MustCompile(`\b` + regexp.QuoteMeta(v) + `\b`).MatchString(log) {
			return v, lineWith(log, v), true
		}
	}
	return "", "", false
}

// failureWord matches a line that says why something stopped, also when it does not call it an error: the shell only
// says "No such file or directory". The log of the application is the last one, so its reason comes before the noise of
// the services around it.
var failureWord = regexp.MustCompile(`(?i)error|exception|fatal|no such file|not found|cannot|can't|could not|denied|` +
	`failed`)

// errorLine returns the last line that says what failed, or the last non-empty line. A warning, a retry or a missing
// library of a graphics card looks like an error and is not the one that stopped the process: it is the reason only
// when nothing else is.
func errorLine(log string) string {
	if msg := LaravelMessage(log); msg != "" {
		return msg
	}
	lines := strings.Split(strings.TrimSpace(log), "\n")
	last, noise := "", ""
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		if l == "" || strings.HasPrefix(l, "---") {
			continue
		}
		if workbench.Noise(l) {
			noise = cmp.Or(noise, l)
			continue
		}
		last = cmp.Or(last, l)
		if failureWord.MatchString(l) {
			return l
		}
	}
	return cmp.Or(last, noise)
}

// lineWith returns the first line of log that contains s.
func lineWith(log, s string) string {
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, s) {
			return strings.TrimSpace(l)
		}
	}
	return s
}

// zeros is a reader of zero bytes: missingVariable only needs the names of the variables.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// repairable returns the failure behind err when a change of the recipe may solve it: not when the machine failed
// (E-98), since no repair and no question changes the machine.
func repairable(err error) (*sandbox.Failure, bool) {
	var f *sandbox.Failure
	if !errors.As(err, &f) || errors.Is(err, ErrMachine) {
		return nil, false
	}
	return f, true
}

// repair changes rc with a candidate of the Guide or, when it has none, with the repair agent, and reports whether to
// try again. A repair agent out of budget is turned off and the assisted flow takes over (CA-EJE-03.2).
func (c Cascade) repair(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure, res *Result, off *bool) (bool,
	error) {
	if next, ok := c.Guide.Next(ctx, *rc, f); ok {
		res.GuidedRepairs++
		*rc = next
		return true, nil
	}
	if c.Repairer == nil || *off || res.RepairIterations >= c.MaxRepairs {
		return false, nil
	}
	res.RepairIterations++
	next, err := c.Repairer.Repair(ctx, *rc, f)
	switch {
	case errors.Is(err, llm.ErrBudgetExceeded):
		c.logger().WarnContext(ctx, "repair agent out of budget, going on with the assisted flow")
		*off = true
		return false, nil
	case err != nil:
		return false, fmt.Errorf("cascade: repair agent: %w", err)
	}
	*rc = next
	return true, nil
}
