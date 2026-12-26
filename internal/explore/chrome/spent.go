package chrome

import (
	"sync"
	"time"
)

// spent adds up in what the time of a browser goes: loading and clicking, waiting for the network to be quiet, and
// reading the page. A limit of time that cuts an exploration says nothing without it.
type spent struct {
	mu                sync.Mutex
	pages, settled    int
	act, settle, read time.Duration
}

// add adds one page: what its load or click took, the wait and the reading. settled says that the network became quiet.
func (s *spent) add(act, settle, read time.Duration, settled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages++
	if settled {
		s.settled++
	}
	s.act, s.settle, s.read = s.act+act, s.settle+settle, s.read+read
}

// TimeSpent tells, as the attributes of a log line, in what the time of the browser went (explore.TimeTeller).
func (l *Launched) TimeSpent() []any {
	s := &l.browser.spent
	s.mu.Lock()
	defer s.mu.Unlock()
	seconds := func(d time.Duration) string { return d.Round(time.Second).String() }
	return []any{"pages", s.pages, "never quiet", s.pages - s.settled, "load or click", seconds(s.act),
		"wait for the network", seconds(s.settle), "read", seconds(s.read)}
}
