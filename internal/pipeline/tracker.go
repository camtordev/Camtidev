package pipeline

import (
	"context"
	"errors"
	"time"
)

// tracker owns the RunStatus of a run: every transition is stamped with the clock, persisted to run.json and
// published as an Event (CA-ORQ-01.1, CA-ORQ-01.2).
type tracker struct {
	ws       Workspace
	clock    Clock
	events   EventSink
	status   RunStatus
	previous map[string]StageStatus
	// revivable holds the indexes of reused stages that implement Reviver and are not revived yet.
	revivable []int
	// rebuilds counts how many times a stage asked for the running system to be built again.
	rebuilds int
}

func newTracker(ctx context.Context, o *Orchestrator) *tracker {
	now := o.clock.Now().UTC()
	runID := o.runID
	if runID == "" {
		runID = now.Format("20060102T150405.000000000Z")
	}
	t := &tracker{
		ws: o.ws, clock: o.clock, events: o.events, previous: map[string]StageStatus{},
		status: RunStatus{
			FormatVersion: StatusFormatVersion, RunID: runID, AnalysisKey: o.ws.AnalysisKey(),
			StartedAt: now, Stages: make([]StageStatus, len(o.stages)),
		},
	}
	for i, s := range o.stages {
		t.status.Stages[i] = StageStatus{Name: s.Name(), State: StatePending}
	}
	if prev, err := o.ws.ReadStatus(ctx); err == nil {
		for _, st := range prev.Stages {
			t.previous[st.Name] = st
		}
	}
	return t
}

func (t *tracker) now() time.Time { return t.clock.Now().UTC() }

func (t *tracker) persist() error { return t.ws.writeStatus(t.status) }

func (t *tracker) emit(kind EventKind, stage string, at time.Time, err error) {
	e := Event{Kind: kind, Stage: stage, Time: at}
	if err != nil {
		e.Err = err.Error()
	}
	t.events.Emit(e)
}

// started marks stage i as running.
func (t *tracker) started(i int) error {
	now := t.now()
	st := &t.status.Stages[i]
	st.State, st.StartedAt, st.LogPath = StateRunning, &now, t.ws.LogPath(st.Name)
	err := t.persist()
	t.emit(EventStageStarted, st.Name, now, nil)
	return err
}

// skipped marks stage i as completed by a previous run, keeping that run's timings when known.
func (t *tracker) skipped(i int) error {
	st := &t.status.Stages[i]
	if prev, ok := t.previous[st.Name]; ok && prev.State == StateCompleted {
		*st = prev
	} else {
		*st = StageStatus{Name: st.Name, State: StateCompleted}
	}
	err := t.persist()
	t.emit(EventStageSkipped, st.Name, t.now(), nil)
	return err
}

// finished marks stage i as completed.
func (t *tracker) finished(i int) error {
	now := t.close(i, StateCompleted, "")
	err := t.persist()
	t.emit(EventStageFinished, t.status.Stages[i].Name, now, nil)
	return err
}

// failed marks stage i as failed with the reason and the log path (CA-ORQ-01.2).
func (t *tracker) failed(i int, cause error) error {
	now := t.close(i, StateFailed, cause.Error())
	st := &t.status.Stages[i]
	st.LogPath = t.ws.LogPath(st.Name)
	err := t.persist()
	t.emit(EventStageFailed, st.Name, now, cause)
	return err
}

func (t *tracker) close(i int, state StageState, reason string) time.Time {
	now := t.now()
	st := &t.status.Stages[i]
	st.State, st.Reason, st.FinishedAt = state, reason, &now
	if st.StartedAt != nil {
		st.DurationMs = now.Sub(*st.StartedAt).Milliseconds()
	}
	return now
}

// done stamps the end of the run and persists it, joining any earlier error.
func (t *tracker) done(runErr error) (RunStatus, error) {
	now := t.now()
	t.status.FinishedAt = &now
	return t.status, errors.Join(runErr, t.persist())
}
