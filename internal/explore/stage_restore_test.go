package explore_test

import (
	"context"
	"errors"
	"testing"
	"time"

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

// dyingLauncher gives a browser that dies in its first visit, and then good ones.
type dyingLauncher struct {
	*exploretest.Launcher
	launches int
}

func (l *dyingLauncher) Launch(ctx context.Context, t explore.Target) (explore.Session, error) {
	l.launches++
	s, err := l.Launcher.Launch(ctx, t)
	if err == nil && l.launches == 1 {
		return deadSession{s}, nil
	}
	return s, err
}

type deadSession struct{ explore.Session }

func (deadSession) Open(context.Context) (explore.Tab, error) {
	return nil, errors.New("connection lost")
}

// HU-EXP-01: a browser that dies in the middle does not cost the whole run (urlhub): another one explores again.
func TestEXP01_AnotherBrowserWhenOneDies(t *testing.T) {
	l := &dyingLauncher{Launcher: &exploretest.Launcher{Site: exploretest.DemoSite()}}
	st := explore.NewStage(explore.StageOptions{Launcher: l, Resetter: &countingResetter{}})

	require.NoError(t, st.Run(context.Background(), stageEnv(t)))

	assert.Equal(t, 2, l.launches)
}

// failingOnce fails in its first reset, as a restore while the application writes may.
type failingOnce struct{ countingResetter }

func (f *failingOnce) Reset(ctx context.Context) error {
	if f.resets == 0 {
		f.resets++
		return errors.New("busy")
	}
	return f.countingResetter.Reset(ctx)
}

// CA-EXP-04.1: a reset that fails once is tried again before the exploration stops (placement-cell).
func TestEXP04_1_ResetTriedAgain(t *testing.T) {
	r := &failingOnce{}
	pause := func(context.Context, time.Duration) error { return nil }
	res, err := explore.New(explore.Deps{Browser: deleteSite(), Resetter: r, Pause: pause}).
		Explore(context.Background(), adminInput())

	require.NoError(t, err)
	assert.NotEmpty(t, res.Report.Resets)
}
