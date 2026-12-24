package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
)

// countingResetter counts the resets.
type countingResetter struct{ resets int }

func (c *countingResetter) Reset(context.Context) error { c.resets++; return nil }

// CA-EXP-04.1: the exploration leaves the template data behind, also without any destructive action: what its probes
// wrote in the forms reached the client in the package.
func TestEXP04_1_LeavesTheTemplateData(t *testing.T) {
	r := &countingResetter{}
	st := explore.NewStage(explore.StageOptions{Launcher: &exploretest.Launcher{Site: exploretest.DemoSite()},
		Resetter: r})

	require.NoError(t, st.Run(context.Background(), stageEnv(t)))

	assert.Positive(t, r.resets)
}
