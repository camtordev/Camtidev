package cascade_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// CA-EJE-06.2: a component found on another port starts again with that port, without the repair agent; if it is still
// not there, the failure is an ordinary one.
func TestEJE06_2_ThePortOfTheApplicationIsUsed(t *testing.T) {
	wrong := func(expected int) error {
		return &sandbox.Failure{Stage: sandbox.StageStart, Component: "app",
			Err: &sandbox.WrongPort{Component: "app", Expected: expected, Actual: 8000}}
	}
	l := &executiontest.Launcher{UpErrors: []error{wrong(3000)}}

	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, nodeApp)))

	require.NoError(t, err)
	assert.Equal(t, 8000, res.Recipe.Components[0].Port)
	assert.Zero(t, res.RepairIterations)

	l = &executiontest.Launcher{UpErrors: []error{wrong(3000), wrong(3000)}}
	_, err = cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, nodeApp)))
	require.Error(t, err)
	assert.Len(t, l.Started, 2)
}
