package llm

import (
	"errors"
	"fmt"
	"net/http"
)

// Sentinel errors of the gateway. Callers match them with errors.Is.
var (
	// ErrInvalidConfig reports an unusable configuration.
	ErrInvalidConfig = errors.New("llm: invalid configuration")
	// ErrUnknownProvider reports a provider name the gateway does not implement.
	ErrUnknownProvider = errors.New("llm: unknown provider")
	// ErrMissingAPIKey reports that the configured API key variable is not set (CA-CLI-01.6).
	ErrMissingAPIKey = errors.New("llm: missing API key")
	// ErrInvalidRequest reports a request without messages or with an unknown tier.
	ErrInvalidRequest = errors.New("llm: invalid request")
	// ErrInvalidSchema reports a request schema that does not compile.
	ErrInvalidSchema = errors.New("llm: invalid output schema")
	// ErrInvalidOutput reports that no schema-valid answer was obtained (CA-LLM-02.2).
	ErrInvalidOutput = errors.New("llm: invalid structured output")
	// ErrBudgetExceeded reports a reached token budget; the CLI exits with code 3 (CA-LLM-03.1).
	ErrBudgetExceeded = errors.New("llm: token budget exceeded")
	// ErrRetriesExhausted reports that every attempt failed with a transient error (CA-LLM-04.3).
	ErrRetriesExhausted = errors.New("llm: retries exhausted")
	// ErrTimeout reports an attempt that exceeded RetryPolicy.AttemptTimeout (CA-LLM-04.2).
	ErrTimeout = errors.New("llm: attempt timed out")
	// ErrUnauthorized reports a key rejected by the provider (HTTP 401 or 403, CA-CLI-01.2).
	ErrUnauthorized = errors.New("llm: unauthorized")
	// ErrModelNotFound reports a model the provider does not know (HTTP 404, CA-CLI-01.3).
	ErrModelNotFound = errors.New("llm: model not found")
	// ErrRateLimited reports HTTP 429.
	ErrRateLimited = errors.New("llm: rate limited")
	// ErrEmptyResponse reports a provider answer without any text.
	ErrEmptyResponse = errors.New("llm: empty response")
)

// StatusError is an HTTP error answered by a provider.
type StatusError struct {
	Provider string
	Code     int
	// Message is the provider's error body or description; it never contains the API key.
	Message string
}

// Error implements error.
func (e *StatusError) Error() string {
	msg := fmt.Sprintf("llm: provider %s answered HTTP %d %s", e.Provider, e.Code, http.StatusText(e.Code))
	if e.Message != "" {
		msg += ": " + e.Message
	}
	return msg
}

// Is maps status codes to the sentinels ErrUnauthorized, ErrModelNotFound and ErrRateLimited.
func (e *StatusError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.Code == http.StatusUnauthorized || e.Code == http.StatusForbidden
	case ErrModelNotFound:
		return e.Code == http.StatusNotFound
	case ErrRateLimited:
		return e.Code == http.StatusTooManyRequests
	}
	return false
}

// RetryError is returned when every attempt failed with a transient error (CA-LLM-04.3).
type RetryError struct {
	Provider string
	Attempts int
	// Cause is the error of the last attempt.
	Cause error
}

// Error implements error, naming provider, cause and attempts.
func (e *RetryError) Error() string {
	return fmt.Sprintf("llm: provider %s failed after %d attempts: %v", e.Provider, e.Attempts, e.Cause)
}

// Unwrap exposes ErrRetriesExhausted and the cause.
func (e *RetryError) Unwrap() []error { return []error{ErrRetriesExhausted, e.Cause} }

// BudgetError is returned before a call when a budget is already spent (CA-LLM-03.1).
type BudgetError struct {
	// Stage is the stage of the request that was cut.
	Stage string
	// Scope is "run" or "stage", the budget that was reached.
	Scope string
	Limit int64
	Used  int64
}

// Error implements error, naming the stage.
func (e *BudgetError) Error() string {
	return fmt.Sprintf("llm: %s token budget reached in stage %q: used %d of %d", e.Scope, e.Stage, e.Used, e.Limit)
}

// Unwrap exposes ErrBudgetExceeded.
func (e *BudgetError) Unwrap() error { return ErrBudgetExceeded }

// OutputError is returned when no schema-valid answer was obtained (CA-LLM-02.2).
type OutputError struct {
	Stage    string
	Attempts int
	// Cause is the validation error of the last answer.
	Cause error
}

// Error implements error.
func (e *OutputError) Error() string {
	return fmt.Sprintf("llm: no valid output for stage %q after %d attempts: %v", e.Stage, e.Attempts, e.Cause)
}

// Unwrap exposes ErrInvalidOutput and the cause.
func (e *OutputError) Unwrap() []error { return []error{ErrInvalidOutput, e.Cause} }
