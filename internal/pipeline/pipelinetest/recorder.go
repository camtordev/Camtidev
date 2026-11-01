package pipelinetest

import (
	"sync"

	"github.com/camtordev/camtidev/internal/pipeline"
)

// Recorder is an EventSink that keeps every event it receives.
type Recorder struct {
	mu     sync.Mutex
	events []pipeline.Event
}

// Emit records e.
func (r *Recorder) Emit(e pipeline.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
}

// Events returns a copy of the recorded events, in order.
func (r *Recorder) Events() []pipeline.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]pipeline.Event(nil), r.events...)
}

// Trace returns each recorded event as "<kind>:<stage>", in order.
func (r *Recorder) Trace() []string {
	events := r.Events()
	out := make([]string, len(events))
	for i, e := range events {
		out[i] = string(e.Kind) + ":" + e.Stage
	}
	return out
}
