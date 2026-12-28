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

// HU-EJE-03 (E-120): a repair that leaves the recipe as it was does not start the same again and again: after one
// identical try, the cascade goes on to the question, minutes earlier.
func TestEJE03_IdenticalStartIsNotRepeated(t *testing.T) {
	fail := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: "W tensorflow: cuda driver not found",
		Err: sandbox.ErrUnhealthy}
	l := &executiontest.Launcher{UpErrors: []error{fail, fail, fail, fail, fail, fail, fail, fail}}
	r := &repairer{}
	_, err := cascade.Cascade{Launcher: l, Repairer: r, MaxRepairs: 5}.Run(context.Background(),
		input(project(t, nodeApp)))

	var qe *cascade.QuestionError
	require.ErrorAs(t, err, &qe)
	assert.Equal(t, 2, r.calls)
	assert.Len(t, l.Started, 2)
}
