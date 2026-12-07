package sandbox

import (
	"context"
	"fmt"
	"net"
	"time"

	"github.com/camtordev/camtidev/internal/execution/recipe"
)

// Project is the part of Compose that WaitReady needs.
type Project interface {
	// Port returns host:port published for the container port of service.
	Port(ctx context.Context, service string, port int) (string, error)
	// Exited fails when a container of the project has stopped.
	Exited(ctx context.Context) error
}

// WaitReady waits until every component other than the web one accepts TCP connections on its
// published port. The web component is checked by the HTTP health check. A container that exits
// stops the wait with ErrExited. Spring backends start slower than their frontends, so the system
// is only up once all of them listen.
func WaitReady(ctx context.Context, p Project, components []recipe.Component, web string, timeout time.Duration,
	clock Clock) error {
	if clock == nil {
		clock = SystemClock{}
	}
	deadline := clock.Now().Add(timeout)
	for _, c := range components {
		if c.Name == web || c.Port == 0 {
			continue
		}
		if err := waitListening(ctx, p, c, deadline, clock); err != nil {
			return err
		}
	}
	return nil
}

func waitListening(ctx context.Context, p Project, c recipe.Component, deadline time.Time, clock Clock) error {
	var last string
	for {
		addr, err := p.Port(ctx, c.Name, c.Port)
		if err == nil {
			conn, dialErr := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", addr)
			if dialErr == nil {
				_ = conn.Close()
				return nil
			}
			last = dialErr.Error()
		} else {
			last = err.Error()
		}
		if err := p.Exited(ctx); err != nil {
			return fmt.Errorf("%w: component %s: %w", ErrUnhealthy, c.Name, err)
		}
		if !clock.Now().Before(deadline) {
			return fmt.Errorf("%w: component %s does not accept connections on port %d: %s",
				ErrUnhealthy, c.Name, c.Port, last)
		}
		if err := clock.Sleep(ctx, time.Second); err != nil {
			return err
		}
	}
}
