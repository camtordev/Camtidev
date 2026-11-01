package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/camtordev/camtidev/internal/pipeline"
)

// Progress prints the stage in course and the progress of a run from orchestrator events
// (CA-CLI-05.4). It prints only on an interactive terminal, so redirected output and --json stay
// clean. Durations come from event times, never from the real clock. It is not safe for concurrent
// use; Consume serializes the events of a channel.
type Progress struct {
	w           io.Writer
	interactive bool
	tr          Translator
	lang        string
	started     map[string]time.Time
	done        int
}

// NewProgress returns a printer that writes to w in lang. interactive tells whether w is a TTY.
func NewProgress(w io.Writer, interactive bool, tr Translator, lang string) *Progress {
	return &Progress{w: w, interactive: interactive, tr: tr, lang: lang, started: map[string]time.Time{}}
}

// Handle prints one event: the stage name when it starts, then its result and the number of
// stages already done.
func (p *Progress) Handle(ev pipeline.Event) {
	if !p.interactive {
		return
	}
	var line string
	switch ev.Kind {
	case pipeline.EventStageStarted:
		p.started[ev.Stage] = ev.Time
		line = p.tr.T(p.lang, keyProgressStarted, ev.Stage)
	case pipeline.EventStageFinished:
		p.done++
		line = p.tr.T(p.lang, keyProgressFinished, ev.Stage, p.elapsedMs(ev), p.done)
	case pipeline.EventStageSkipped:
		p.done++
		line = p.tr.T(p.lang, keyProgressSkipped, ev.Stage, p.done)
	case pipeline.EventStageFailed:
		line = p.tr.T(p.lang, keyProgressFailed, ev.Stage, ev.Err)
	default:
		return
	}
	_, _ = fmt.Fprintln(p.w, line)
}

// Consume handles events until the channel closes or ctx ends.
func (p *Progress) Consume(ctx context.Context, events <-chan pipeline.Event) error {
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("cli: progress: %w", ctx.Err())
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			p.Handle(ev)
		}
	}
}

// elapsedMs is the time since the start event of the stage, or 0 when it was not seen.
func (p *Progress) elapsedMs(ev pipeline.Event) int64 {
	start, ok := p.started[ev.Stage]
	if !ok {
		return 0
	}
	delete(p.started, ev.Stage)
	return ev.Time.Sub(start).Milliseconds()
}
