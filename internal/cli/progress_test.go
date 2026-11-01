package cli_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/cli"
	"github.com/camtordev/camtidev/internal/cli/clitest"
	"github.com/camtordev/camtidev/internal/pipeline"
)

func stageEvents() []pipeline.Event {
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	return []pipeline.Event{
		{Kind: pipeline.EventStageStarted, Stage: "ingest", Time: t0},
		{Kind: pipeline.EventStageFinished, Stage: "ingest", Time: t0.Add(1200 * time.Millisecond)},
		{Kind: pipeline.EventStageSkipped, Stage: "analysis", Time: t0.Add(2 * time.Second)},
		{Kind: pipeline.EventStageStarted, Stage: "execution", Time: t0.Add(3 * time.Second)},
		{Kind: pipeline.EventStageFailed, Stage: "execution", Time: t0.Add(4 * time.Second), Err: "port busy"},
	}
}

func TestProgressInteractive(t *testing.T) {
	t.Run("T-CLI-05.4 each stage name is printed when it starts", func(t *testing.T) {
		term := &clitest.Terminal{Interactive: true}
		p := cli.NewProgress(term, term.Interactive, realCatalog(t), "en")

		for _, ev := range stageEvents() {
			before := term.Len()
			p.Handle(ev)
			if ev.Kind == pipeline.EventStageStarted {
				assert.Contains(t, term.String()[before:], ev.Stage, "stage shown when it starts")
			}
		}
		out := term.String()
		assert.Contains(t, out, "1200 ms")
		assert.Contains(t, out, "port busy")
		assert.Contains(t, out, "analysis")
		assert.Contains(t, out, "2 done", "progress counts finished and skipped stages")
		assert.NotContains(t, out, "cli.")
	})
}

func TestProgressNotInteractive(t *testing.T) {
	term := &clitest.Terminal{}
	p := cli.NewProgress(term, term.Interactive, realCatalog(t), "es")
	for _, ev := range stageEvents() {
		p.Handle(ev)
	}
	assert.Empty(t, term.String(), "no progress noise outside a terminal")
}

func TestProgressConsume(t *testing.T) {
	term := &clitest.Terminal{Interactive: true}
	p := cli.NewProgress(term, true, realCatalog(t), "es")
	events := make(chan pipeline.Event, len(stageEvents()))
	for _, ev := range stageEvents() {
		events <- ev
	}
	close(events)

	require.NoError(t, p.Consume(context.Background(), events))
	assert.Equal(t, 5, strings.Count(term.String(), "\n"))
}

func TestProgressConsumeCanceled(t *testing.T) {
	p := cli.NewProgress(&clitest.Terminal{}, false, realCatalog(t), "es")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	assert.ErrorIs(t, p.Consume(ctx, make(chan pipeline.Event)), context.Canceled)
}
