package chrome

import (
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/camtordev/bunji/internal/explore"
)

// strikes is how many pages in a row a request has to keep from becoming quiet to be background noise.
const strikes = 3

// noise learns which requests never let a page become quiet: a script that asks again and again for a service that the
// sandbox does not have, or a connection that stays open. They say nothing of the page, and each one would cost it the
// whole wait. Nothing is lost: the pages that taught it were already read without its end.
type noise struct {
	mu    sync.Mutex
	count map[string]int
}

// variable matches the segments of an address that change from one page to the next.
var variable = regexp.MustCompile(`^(?:\d+|[0-9a-fA-F-]{16,}|[A-Za-z0-9_-]*\d[A-Za-z0-9_-]{11,})$`)

// noiseKey names the requests that are the same one in every page.
func noiseKey(r explore.Request) string {
	u, err := url.Parse(r.URL)
	if err != nil {
		return r.Method + " " + r.URL
	}
	parts := strings.Split(u.Path, "/")
	for i, p := range parts {
		if variable.MatchString(p) {
			parts[i] = "*"
		}
	}
	return r.Method + " " + u.Host + strings.Join(parts, "/")
}

// is reports whether a request is noise. The document of a page never is.
func (n *noise) is(r explore.Request) bool {
	if n == nil || r.Type == "Document" {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.count[noiseKey(r)] >= strikes
}

// learn takes what a page asked for: awake are the requests that were still going when the wait ended, and calm the
// ones of a page that became quiet, which start to count again.
func (n *noise) learn(awake, calm []explore.Request) {
	if n == nil {
		return
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.count == nil {
		n.count = map[string]int{}
	}
	for _, r := range calm {
		if k := noiseKey(r); n.count[k] < strikes {
			delete(n.count, k)
		}
	}
	seen := map[string]bool{}
	for _, r := range awake {
		if k := noiseKey(r); !seen[k] {
			seen[k] = true
			n.count[k]++
		}
	}
}

// settled tells the noise how the wait of the action of m ended.
func (l *eventLog) settled(m mark, quiet bool, d time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var awake, calm []explore.Request
	for _, e := range l.entries[min(m.entries, len(l.entries)):] {
		switch {
		case quiet:
			calm = append(calm, e.req)
		case !e.done || time.Since(e.at) < 2*d:
			awake = append(awake, e.req)
		}
	}
	l.noise.learn(awake, calm)
}

// touch notes that something of a request arrived.
func (l *eventLog) touch(e *entry) {
	e.at = time.Now()
	if !l.noise.is(e.req) {
		l.last = e.at
	}
}
