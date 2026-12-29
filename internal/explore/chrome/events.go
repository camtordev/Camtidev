package chrome

import (
	"context"
	"iter"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// entry is one hop of a request seen by the tab; a redirect adds a hop with the same ID.
type entry struct {
	id   network.RequestID
	req  explore.Request
	done bool
	// at is when its last event arrived.
	at time.Time
}

// hop identifies one hop: the events of the protocol arrive on separate iterators, so a response
// can come before the hop it answers is recorded.
type hop struct {
	id  network.RequestID
	url string
}

// eventLog collects the network requests and the uncaught exceptions of a tab, in arrival order.
type eventLog struct {
	mu         sync.Mutex
	entries    []entry
	early      map[hop]int
	ended      map[network.RequestID]*network.EventLoadingFailed
	exceptions []string
	dialogs    int
	last       time.Time
	// marked is when the last action began.
	marked time.Time
	wg     sync.WaitGroup
	// accept makes the tab accept the JavaScript dialogs, while a destructive action is confirmed
	// (HU-EXP-04); otherwise they are dismissed.
	accept atomic.Bool
	// noise is what the tabs of the browser learned to ignore.
	noise *noise
}

// mark is a position in the log; an action reads what happened after its mark.
type mark struct {
	entries, exceptions, dialogs int
	// at is when the action began.
	at time.Time
}

// listen subscribes to the events of the tab of ctx until ctx ends. JavaScript dialogs are
// counted and dismissed so they never block the page, unless accept is set.
func (l *eventLog) listen(ctx context.Context) {
	l.early, l.ended = map[hop]int{}, map[network.RequestID]*network.EventLoadingFailed{}
	sent := chromedp.Events(ctx, network.RequestWillBeSent)
	got := chromedp.Events(ctx, network.ResponseReceived)
	finished := chromedp.Events(ctx, network.LoadingFinished)
	failed := chromedp.Events(ctx, network.LoadingFailed)
	thrown := chromedp.Events(ctx, runtime.ExceptionThrown)
	dialogs := chromedp.Events(ctx, page.JavascriptDialogOpening)
	consume(l, sent, func(ev network.EventRequestWillBeSent) { l.sent(&ev) })
	consume(l, got, func(ev network.EventResponseReceived) {
		l.response(hop{id: ev.RequestID, url: ev.Response.URL}, int(ev.Response.Status))
	})
	consume(l, finished, func(ev network.EventLoadingFinished) { l.end(ev.RequestID, nil) })
	consume(l, failed, func(ev network.EventLoadingFailed) { l.end(ev.RequestID, &ev) })
	consume(l, thrown, func(ev runtime.EventExceptionThrown) { l.exception(&ev) })
	consume(l, dialogs, func(page.EventJavascriptDialogOpening) {
		l.mu.Lock()
		l.dialogs++
		l.mu.Unlock()
		_, _ = chromedp.Call(ctx, page.HandleJavaScriptDialog,
			page.HandleJavaScriptDialogParams{Accept: l.accept.Load()})
	})
}

// consume ranges over events in a goroutine of the log until the tab ends.
func consume[E any](l *eventLog, events iter.Seq2[E, error], f func(E)) {
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		for ev, err := range events {
			if err != nil {
				return
			}
			f(ev)
		}
	}()
}

// sent adds a hop; a redirect closes the previous hop of the same request with its status.
func (l *eventLog) sent(ev *network.EventRequestWillBeSent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if rr := ev.RedirectResponse; rr != nil {
		for i := len(l.entries) - 1; i >= 0; i-- {
			if e := &l.entries[i]; e.id == ev.RequestID && e.req.URL == rr.URL {
				e.req.Status, e.done = int(rr.Status), true
				break
			}
		}
	}
	e := entry{id: ev.RequestID, req: explore.Request{Method: ev.Request.Method, URL: ev.Request.URL,
		Type: string(ev.Type), SendsSession: sendsSession(ev.Request.Headers), Body: bodyOf(ev.Request)}}
	h := hop{id: ev.RequestID, url: ev.Request.URL}
	if status, ok := l.early[h]; ok {
		e.req.Status = status
		delete(l.early, h)
	}
	if f, ok := l.ended[ev.RequestID]; ok {
		e.done = true
		applyFailure(&e.req, f)
	}
	l.touch(&e)
	l.entries = append(l.entries, e)
}

// sessionHeader matches the names of the headers that carry a session; csrfHeader, the ones that only prove where the
// request comes from.
var (
	sessionHeader = regexp.MustCompile(`(?i)authorization|token|session|jwt`)
	csrfHeader    = regexp.MustCompile(`(?i)csrf|xsrf`)
)

// sendsSession reports whether the headers that a script set carry a session. The value is only checked to be one: a
// page without a session often sends "Bearer null".
func sendsSession(headers network.Headers) bool {
	for name, v := range headers {
		if !sessionHeader.MatchString(name) || csrfHeader.MatchString(name) {
			continue
		}
		value, _ := v.(string)
		words := strings.Fields(value)
		if len(words) == 0 {
			continue
		}
		switch strings.ToLower(words[len(words)-1]) {
		case "null", "undefined", "bearer", "token", "basic", "false":
			continue
		}
		return true
	}
	return false
}

// response sets the status of its hop, or keeps it until the hop is recorded.
func (l *eventLog) response(h hop, status int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.entries) - 1; i >= 0; i-- {
		if e := &l.entries[i]; e.id == h.id && e.req.URL == h.url {
			e.req.Status = status
			l.touch(e)
			return
		}
	}
	l.last = time.Now()
	l.early[h] = status
}

// end marks every hop of a request as finished; a failure goes to its last hop.
func (l *eventLog) end(id network.RequestID, failure *network.EventLoadingFailed) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ended[id] = failure
	lastHop := -1
	for i := range l.entries {
		if l.entries[i].id == id {
			l.entries[i].done = true
			lastHop = i
		}
	}
	if lastHop >= 0 {
		applyFailure(&l.entries[lastHop].req, failure)
		l.touch(&l.entries[lastHop])
		return
	}
	l.last = time.Now()
}

func applyFailure(r *explore.Request, f *network.EventLoadingFailed) {
	if f != nil && !f.Canceled {
		r.Failed, r.Error = true, f.ErrorText
	}
}

func (l *eventLog) exception(ev *runtime.EventExceptionThrown) {
	text := ev.ExceptionDetails.Text
	if ex := ev.ExceptionDetails.Exception; ex != nil && ex.Description != "" {
		text, _, _ = strings.Cut(ex.Description, "\n")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slices.Contains(l.exceptions, text) { // the same one again says nothing new
		l.last = time.Now()
	}
	l.exceptions = append(l.exceptions, text)
}

func (l *eventLog) mark() mark {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.marked = time.Now()
	return mark{entries: len(l.entries), exceptions: len(l.exceptions), dialogs: l.dialogs, at: l.marked}
}

// latest reports whether no action began after the one of m.
func (l *eventLog) latest(m mark) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.marked.Equal(m.at)
}

// dialogsSince reports whether a JavaScript dialog opened after m.
func (l *eventLog) dialogsSince(m mark) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.dialogs > m.dialogs
}

// quiet reports whether no request is in flight and no event arrived for d, counted from the
// last event or from start, whichever is later.
func (l *eventLog) quiet(m mark, start time.Time, d time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, e := range l.entries[m.entries:] {
		if !e.done && !l.noise.is(e.req) {
			return false
		}
	}
	last := l.last
	if start.After(last) {
		last = start
	}
	return time.Since(last) >= d
}

// since returns the requests and exceptions after m. Documents keep their order, which is the
// redirect chain; the other requests are sorted by URL so that two runs list them alike.
func (l *eventLog) since(m mark) ([]explore.Request, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var docs, rest []explore.Request
	for _, e := range l.entries[m.entries:] {
		if e.req.Type == string(network.ResourceTypeDocument) {
			docs = append(docs, e.req)
		} else {
			rest = append(rest, e.req)
		}
	}
	slices.SortStableFunc(rest, func(a, b explore.Request) int {
		return strings.Compare(a.Method+" "+a.URL, b.Method+" "+b.URL)
	})
	return append(docs, rest...), slices.Clone(l.exceptions[m.exceptions:])
}

// lastCallStatus returns the status of the last XHR or fetch after m that the server answered, in arrival order:
// the answer to a submission a script sends (Inertia, a single-page app), where no document loads. When it is an error
// or the submission itself was one, the submission decides: the page that follows a login may ask for something that
// the role cannot read, and that is not a login that the server rejected.
func (l *eventLog) lastCallStatus(m mark) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	last, sent := 0, 0
	for _, e := range l.entries[m.entries:] {
		r := e.req
		if (r.Type != string(network.ResourceTypeXHR) && r.Type != string(network.ResourceTypeFetch)) ||
			r.Status <= 0 || r.Failed {
			continue
		}
		last = r.Status
		if r.Method != http.MethodGet {
			sent = r.Status
		}
	}
	if sent != 0 && (sent >= http.StatusBadRequest || last >= http.StatusBadRequest) {
		return sent
	}
	return last
}
