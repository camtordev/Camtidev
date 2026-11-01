package cli

import (
	"errors"
	"fmt"

	"github.com/camtordev/camtidev/internal/llm"
)

// UserError carries a translatable message for an error shown to the dev. Its cause, reachable
// with errors.Is and errors.As, decides the exit code.
type UserError struct {
	// Key is the translation key of the message.
	Key string
	// Args are the arguments of the message.
	Args []any
	// Err is the cause.
	Err error
}

// Error returns the untranslated cause.
func (e *UserError) Error() string {
	if e.Err == nil {
		return e.Key
	}
	return e.Err.Error()
}

// Unwrap returns the cause.
func (e *UserError) Unwrap() error { return e.Err }

// usageError wraps err as a usage error with a translated message.
func usageError(key string, err error, args ...any) error {
	return &UserError{Key: key, Args: args, Err: fmt.Errorf("%w: %w", ErrUsage, err)}
}

// message translates err for the dev: the outermost UserError gives the message; otherwise the
// category of the error prefixes its text.
func (a *App) message(lang string, err error) string {
	var ue *UserError
	if errors.As(err, &ue) {
		return a.tr.T(lang, ue.Key, ue.Args...)
	}
	switch {
	case errors.Is(err, ErrBudgetExhausted), errors.Is(err, llm.ErrBudgetExceeded):
		return a.tr.T(lang, keyErrorBudget, err.Error())
	case errors.Is(err, ErrTargetSystem):
		return a.tr.T(lang, keyErrorTarget, err.Error())
	case errors.Is(err, ErrUsage):
		return a.tr.T(lang, keyErrorUsage, err.Error())
	default:
		return err.Error()
	}
}
