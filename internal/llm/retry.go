package llm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// retrier runs one provider call with the transient-failure policy of HU-LLM-04.
type retrier struct {
	policy   RetryPolicy
	provider Provider
	clock    Clock
	sleeper  Sleeper
	rand     Rand
	log      *slog.Logger
}

// do calls the provider until success, a permanent error or MaxAttempts transient failures.
func (r *retrier) do(ctx context.Context, call Call) (Result, error) {
	var last error
	for attempt := 1; attempt <= r.policy.MaxAttempts; attempt++ {
		res, err := r.attempt(ctx, call)
		if err == nil {
			return res, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, fmt.Errorf("llm: provider %s: %w", r.provider.Name(), ctxErr)
		}
		if !retryable(err) {
			return Result{}, fmt.Errorf("llm: provider %s: %w", r.provider.Name(), err)
		}
		last = err
		if attempt == r.policy.MaxAttempts {
			break
		}
		wait := r.backoff(attempt)
		r.log.WarnContext(ctx, "llm retry", "provider", r.provider.Name(), "model", call.Model,
			"attempt", attempt, "wait", wait, "cause", err.Error())
		if err := r.sleeper.Sleep(ctx, wait); err != nil {
			return Result{}, fmt.Errorf("llm: provider %s: %w", r.provider.Name(), err)
		}
	}
	return Result{}, &RetryError{Provider: r.provider.Name(), Attempts: r.policy.MaxAttempts, Cause: last}
}

// attempt performs one call bounded by AttemptTimeout, measured on the injected clock.
func (r *retrier) attempt(ctx context.Context, call Call) (Result, error) {
	actx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		select {
		case <-r.clock.After(r.policy.AttemptTimeout):
			cancel(ErrTimeout)
		case <-actx.Done():
		}
	}()
	res, err := r.provider.Call(actx, call)
	if errors.Is(context.Cause(actx), ErrTimeout) && ctx.Err() == nil {
		return Result{}, fmt.Errorf("%w after %s", ErrTimeout, r.policy.AttemptTimeout)
	}
	return res, err
}

// backoff is BaseDelay*2^(attempt-1), capped at MaxDelay, plus up to 50% jitter. Waits grow strictly
// until the cap because each base doubles while the jitter adds at most half of it (CA-LLM-04.1).
func (r *retrier) backoff(attempt int) time.Duration {
	d := r.policy.BaseDelay
	for i := 1; i < attempt && d < r.policy.MaxDelay; i++ {
		d *= 2
	}
	d = min(d, r.policy.MaxDelay)
	return d + time.Duration(r.rand.Float64()*float64(d)/2)
}

// retryable reports transient failures: 408, 429, 5xx and timeouts (CA-LLM-04.1, CA-LLM-04.2).
func retryable(err error) bool {
	if errors.Is(err, ErrTimeout) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var status *StatusError
	if errors.As(err, &status) {
		return status.Code == http.StatusRequestTimeout || status.Code == http.StatusTooManyRequests ||
			status.Code >= http.StatusInternalServerError
	}
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
