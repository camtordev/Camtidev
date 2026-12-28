package cascade

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Kind is the type of a question (HU-EJE-04).
type Kind string

// Question kinds.
const (
	// KindVariable asks the value of a runtime variable without value in .env.example.
	KindVariable Kind = "variable"
	// KindVersion asks the runtime version of a component.
	KindVersion Kind = "version"
	// KindCommand asks the start command of a component.
	KindCommand Kind = "command"
	// KindBuildVariable asks Railpack variables for a component, as NAME=value lines.
	KindBuildVariable Kind = "build_variable"
	// KindService asks which service a variable pointing to localhost needs.
	KindService Kind = "service"
	// KindChoice asks to pick one of Options.
	KindChoice Kind = "choice"
	// KindData asks the command that loads the data of the application, run in its container.
	KindData Kind = "data"
	// KindUsers asks the login with which a role enters.
	KindUsers Kind = "users"
	// KindPassword asks the password of that login; its answer is never written in the recipe.
	KindPassword Kind = "password"
)

// NoAnswer is the answer that declines a question.
const NoAnswer = "none"

// ErrNeedsAnswer reports a question that has no answer in non-interactive mode (CA-EJE-04.3).
var ErrNeedsAnswer = errors.New("cascade: an answer from the dev is required")

// Question is one concrete thing the cascade cannot deduce. Texts are translated by the CLI from
// Kind, Subject and Error.
type Question struct {
	// ID identifies the answer in the recipe, e.g. env.SUPPORT_EMAIL.
	ID string `json:"id"`
	// Kind is the type of the question.
	Kind Kind `json:"kind"`
	// Component is the component concerned, if any.
	Component string `json:"component,omitempty"`
	// Subject is what is asked about: a variable, a language or a command.
	Subject string `json:"subject"`
	// Error is the error line that triggered the question (CA-EJE-04.1).
	Error string `json:"error"`
	// Options are the accepted answers of a KindChoice question.
	Options []string `json:"options,omitempty"`
}

// Asker answers questions. The CLI asks in the terminal; without one the question becomes a
// *QuestionError.
type Asker interface {
	// Ask returns the answer of the dev, or an error wrapping ErrNeedsAnswer.
	Ask(ctx context.Context, q Question) (string, error)
}

// QuestionError carries an unanswered question. It matches ErrNeedsAnswer with errors.Is.
type QuestionError struct {
	// Question is the unanswered question.
	Question Question
}

// Error returns the question ID and its triggering error.
func (e *QuestionError) Error() string {
	return fmt.Sprintf("%v: %s (%s %s): %s", ErrNeedsAnswer, e.Question.ID, e.Question.Kind, e.Question.Subject,
		e.Question.Error)
}

// Unwrap returns ErrNeedsAnswer.
func (e *QuestionError) Unwrap() error { return ErrNeedsAnswer }

// NonInteractive is the Asker of non-interactive runs: every question becomes a *QuestionError.
type NonInteractive struct{}

// Ask returns a *QuestionError.
func (NonInteractive) Ask(_ context.Context, q Question) (string, error) {
	return "", &QuestionError{Question: q}
}

// versionVars are the Railpack variables that fix the runtime version of a language.
var versionVars = map[string]string{
	"php": "RAILPACK_PHP_VERSION", "node": "RAILPACK_NODE_VERSION", "javascript": "RAILPACK_NODE_VERSION",
	"typescript": "RAILPACK_NODE_VERSION", "java": "RAILPACK_JDK_VERSION", "python": "RAILPACK_PYTHON_VERSION",
	"ruby": "RAILPACK_RUBY_VERSION",
}

// serviceAnswer is the YAML answer of a KindService question.
type serviceAnswer struct {
	Image string `yaml:"image"`
	Port  int    `yaml:"port"`
	URL   string `yaml:"url"`
}

// apply writes the answer of q into rc. Declined questions change nothing.
func apply(rc *recipe.Recipe, q Question, answer string) error {
	answer = strings.TrimSpace(answer)
	if answer == NoAnswer || answer == "" || q.Kind == KindChoice || q.Kind == KindData || q.Kind == KindUsers ||
		q.Kind == KindPassword {
		return nil // the later stages use them
	}
	switch q.Kind {
	case KindVariable:
		for i := range rc.Components {
			setVar(&rc.Components[i].Env, q.Subject, answer)
		}
	case KindService:
		return applyService(rc, q.Subject, answer)
	default:
		i := slices.IndexFunc(rc.Components, func(c recipe.Component) bool { return c.Name == q.Component })
		if i < 0 {
			return fmt.Errorf("cascade: answer %s: unknown component %q", q.ID, q.Component)
		}
		return applyBuild(&rc.Components[i], q, answer)
	}
	return nil
}

func applyBuild(c *recipe.Component, q Question, answer string) error {
	switch q.Kind {
	case KindVersion:
		name, ok := versionVars[c.Language]
		if !ok {
			return fmt.Errorf("cascade: answer %s: no version variable for %q", q.ID, c.Language)
		}
		setVar(&c.BuildEnv, name, answer)
	case KindCommand:
		setVar(&c.BuildEnv, "RAILPACK_START_CMD", answer)
	case KindBuildVariable:
		vars, err := parseAssignments(answer)
		if err != nil {
			return fmt.Errorf("cascade: answer %s: %w", q.ID, err)
		}
		for _, k := range slices.Sorted(maps.Keys(vars)) {
			setVar(&c.BuildEnv, k, vars[k])
		}
	}
	return nil
}

func applyService(rc *recipe.Recipe, variable, answer string) error {
	var sa serviceAnswer
	if err := yaml.Unmarshal([]byte(answer), &sa); err != nil || sa.Image == "" {
		return fmt.Errorf("cascade: answer service.%s needs YAML with image, port and url: %v", variable, err)
	}
	name := strings.ToLower(strings.ReplaceAll(variable, "_", "-"))
	svc := recipe.Service{Name: name, Kind: recipe.KindOther, Image: sa.Image, Port: sa.Port}
	rc.Services = append(rc.Services, svc)
	if sa.URL != "" {
		for i := range rc.Components {
			setVar(&rc.Components[i].Env, variable, sa.URL)
		}
	}
	return nil
}

// parseAssignments reads NAME=value lines or a YAML map.
func parseAssignments(answer string) (map[string]string, error) {
	vars := map[string]string{}
	for _, line := range strings.Split(answer, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			k, v, ok = strings.Cut(line, ":")
		}
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("line %q is not NAME=value", line)
		}
		vars[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return vars, nil
}

func setVar(m *map[string]string, k, v string) {
	if *m == nil {
		*m = map[string]string{}
	}
	(*m)[k] = v
}
