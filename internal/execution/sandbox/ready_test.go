package sandbox

import (
	"context"
	"errors"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

type fakeProject struct {
	addrs  map[string]string
	exited error
}

func (f fakeProject) Port(_ context.Context, service string, _ int) (string, error) {
	return f.addrs[service], nil
}

func (f fakeProject) Exited(context.Context) error { return f.exited }

type stepClock struct{ now time.Time }

func (c *stepClock) Now() time.Time { return c.now }

func (c *stepClock) Sleep(_ context.Context, d time.Duration) error {
	c.now = c.now.Add(d)
	return nil
}

func listenOnFreePort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	return ln.Addr().String()
}

func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := ln.Addr().String()
	require.NoError(t, ln.Close())
	return addr
}

// TestEJE02_3_WaitReadyWaitsForEveryComponent covers the readiness part of T-EJE-02.3: the system is not
// started until every component accepts connections, not only the web one.
func TestEJE02_3_WaitReadyWaitsForEveryComponent(t *testing.T) {
	comps := []recipe.Component{{Name: "frontend", Port: 80}, {Name: "backend", Port: 8080}}
	project := fakeProject{addrs: map[string]string{"frontend": listenOnFreePort(t), "backend": closedAddr(t)}}
	clock := &stepClock{now: time.Unix(0, 0)}

	err := WaitReady(context.Background(), project, comps, "frontend", 5*time.Second, clock)

	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnhealthy)
	assert.Contains(t, err.Error(), "backend")
}

// TestEJE02_3_WaitReadyPassesWhenAllListen is the success side of the same check.
func TestEJE02_3_WaitReadyPassesWhenAllListen(t *testing.T) {
	comps := []recipe.Component{{Name: "frontend", Port: 80}, {Name: "backend", Port: 8080}}
	project := fakeProject{addrs: map[string]string{"frontend": listenOnFreePort(t), "backend": listenOnFreePort(t)}}

	err := WaitReady(context.Background(), project, comps, "frontend", 5*time.Second, &stepClock{now: time.Unix(0, 0)})

	assert.NoError(t, err)
}

// TestEJE02_3_WaitReadyReportsExitedComponent checks that a crashed component stops the wait at once.
func TestEJE02_3_WaitReadyReportsExitedComponent(t *testing.T) {
	comps := []recipe.Component{{Name: "frontend", Port: 80}, {Name: "backend", Port: 8080}}
	project := fakeProject{
		addrs:  map[string]string{"frontend": listenOnFreePort(t), "backend": "127.0.0.1:" + strconv.Itoa(1)},
		exited: errors.Join(ErrExited, errors.New("backend")),
	}

	err := WaitReady(context.Background(), project, comps, "frontend", 5*time.Second, &stepClock{now: time.Unix(0, 0)})

	assert.ErrorIs(t, err, ErrExited)
}

// CA-EJE-06.2: a port that Docker publishes accepts connections before the program listens, and closes them at once:
// that is not a component that is ready (F-RS).
func TestEJE06_2_PublishedPortWithoutProgram(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	open := func(addr string) bool {
		conn, err := net.Dial("tcp", addr)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		return staysOpen(conn)
	}

	assert.False(t, open(ln.Addr().String()))
	assert.True(t, open(listenOnFreePort(t)))
}
