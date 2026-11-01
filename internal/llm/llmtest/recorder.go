package llmtest

import (
	"context"
	"sync"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// Recorder collects usage records; when Err is set, Record fails with it.
type Recorder struct {
	Err error

	mu      sync.Mutex
	records []telemetry.UsageRecord
}

// Record stores rec, or fails with r.Err.
func (r *Recorder) Record(_ context.Context, rec telemetry.UsageRecord) error {
	if r.Err != nil {
		return r.Err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.records = append(r.records, rec)
	return nil
}

// Records returns the stored records in order.
func (r *Recorder) Records() []telemetry.UsageRecord {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]telemetry.UsageRecord(nil), r.records...)
}
