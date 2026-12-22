package sandbox

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// closedProject is a project of the closed sandbox: no component publishes a port, and the probe says whether a
// component listens from inside the network.
type closedProject struct {
	fakeProject
	listening map[string]bool
}

func (closedProject) Port(context.Context, string, int) (string, error) {
	return "", errors.New("publishes no port")
}

func (p closedProject) Probe(_ context.Context, service string, _ int) error {
	if p.listening[service] {
		return nil
	}
	return errors.New("connection refused")
}

// TestEJE09_WaitReadyProbesFromInsideTheClosedNetwork: in the closed sandbox only the gateway publishes a port, so
// a component is ready when it accepts connections from inside the network (HU-EJE-09).
func TestEJE09_WaitReadyProbesFromInsideTheClosedNetwork(t *testing.T) {
	comps := []recipe.Component{{Name: "gateway", Port: 8080}, {Name: "app", Port: 3000}}
	project := closedProject{listening: map[string]bool{"app": true}}

	require.NoError(t, WaitReady(context.Background(), project, comps, "gateway", 5*time.Second, &stepClock{}))

	project.listening["app"] = false
	err := WaitReady(context.Background(), project, comps, "gateway", 3*time.Second, &stepClock{})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrUnhealthy)
}
