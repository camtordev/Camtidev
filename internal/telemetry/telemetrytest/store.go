package telemetrytest

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// MemoryStore is an in-memory telemetry.UsageStore. Err, when set, is returned by every call.
type MemoryStore struct {
	mu      sync.Mutex
	records []telemetry.UsageRecord
	// Err makes Append and Load fail, to test error paths.
	Err error
}

var _ telemetry.UsageStore = (*MemoryStore)(nil)

// Append keeps rec in memory.
func (s *MemoryStore) Append(ctx context.Context, rec telemetry.UsageRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return fmt.Errorf("memory store: %w", s.Err)
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("memory store: %w", err)
	}
	s.records = append(s.records, rec)
	return nil
}

// Load returns a copy of the records in insertion order.
func (s *MemoryStore) Load(ctx context.Context) ([]telemetry.UsageRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Err != nil {
		return nil, fmt.Errorf("memory store: %w", s.Err)
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("memory store: %w", err)
	}
	return slices.Clone(s.records), nil
}

// Records returns a copy of the stored records.
func (s *MemoryStore) Records() []telemetry.UsageRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.records)
}
