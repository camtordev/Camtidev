package sandbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Project is the part of Compose that WaitReady needs.
type Project interface {
	// Port returns host:port published for the container port of service.
	Port(ctx context.Context, service string, port int) (string, error)
	// Exited fails when a container of the project has stopped.
	Exited(ctx context.Context) error
}

// prober is implemented by the projects that can test a port from inside their network. In the closed sandbox only
// the gateway publishes a port, so the other components are tested this way.
type prober interface {
	Probe(ctx context.Context, service string, port int) error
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
		ok, why := listens(ctx, p, c)
		if ok {
			return nil
		}
		last = why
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

// listens tests c once: through its published port or, in the closed sandbox where nothing but the gateway
// publishes one, from inside the network. It returns the reason when c does not listen yet.
func listens(ctx context.Context, p Project, c recipe.Component) (bool, string) {
	addr, err := p.Port(ctx, c.Name, c.Port)
	if err != nil {
		if pr, ok := p.(prober); ok && pr.Probe(ctx, c.Name, c.Port) == nil {
			return true, ""
		}
		return false, err.Error()
	}
	conn, dialErr := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", addr)
	if dialErr != nil {
		return false, dialErr.Error()
	}
	defer func() { _ = conn.Close() }()
	if !staysOpen(conn) {
		return false, "the connection is closed at once"
	}
	return true, ""
}

// staysOpen reports whether a program is behind conn. Docker accepts the connections to a published port before the
// program listens, and closes them at once; a server waits for the request.
func staysOpen(conn net.Conn) bool {
	if err := conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
		return false
	}
	n, err := conn.Read(make([]byte, 1))
	var timeout net.Error
	return n > 0 || (errors.As(err, &timeout) && timeout.Timeout())
}
