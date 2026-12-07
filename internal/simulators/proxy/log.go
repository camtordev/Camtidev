package proxy

import (
	"encoding/json"
	"io"
	"sync"
	"time"
)

// NoSimulator is the value of Entry.Simulator when no simulator answered the request.
const NoSimulator = "sin simulador"

// Entry is one request that reached the proxy. The time is a separate field so the rest compares across runs.
type Entry struct {
	Host      string `json:"host"`
	Method    string `json:"method"`
	Path      string `json:"path"`
	Simulator string `json:"simulator"`
	Time      string `json:"time"`
}

// Log records the entries in memory and, when given, as JSON lines.
type Log struct {
	mu      sync.Mutex
	entries []Entry
	out     io.Writer
}

// NewLog creates a log; out may be nil.
func NewLog(out io.Writer) *Log { return &Log{out: out} }

// Add records an entry.
func (l *Log) Add(e Entry, at time.Time) {
	e.Time = at.UTC().Format(time.RFC3339Nano)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, e)
	if l.out != nil {
		if b, err := json.Marshal(e); err == nil {
			_, _ = l.out.Write(append(b, '\n'))
		}
	}
}

// Entries returns a copy of the entries.
func (l *Log) Entries() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry(nil), l.entries...)
}
