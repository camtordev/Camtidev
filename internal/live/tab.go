package live

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type none = struct{}

// tab is a page with a session of its own: it shares no cookie with the other roles.
type tab struct {
	b       *browser
	session string
	host    string
	open    atomic.Bool // open lets the writes pass; it is true only while the tab enters the system.
	blocked atomic.Int64
	// proven says whether an address of the system can be opened, and nil that all can. clicking is true while a button
	// is tried: then the page may only ask for what is proven too.
	proven   func(path string) bool
	clicking atomic.Bool
	avoided  map[string]bool
	mu       sync.Mutex
	status   int
}

func (b *browser) tab(ctx context.Context, host string) (*tab, error) {
	var c struct{ BrowserContextID string }
	var t struct{ TargetID string }
	var s struct{ SessionID string }
	if err := b.call(ctx, "", "Target.createBrowserContext", none{}, &c); err != nil {
		return nil, err
	}
	if err := b.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank",
		"browserContextId": c.BrowserContextID,
		"width":            1280, "height": 720}, &t); err != nil {
		return nil, err
	}
	if err := b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": t.TargetID, "flatten": true},
		&s); err != nil {
		return nil, err
	}
	x := &tab{b: b, session: s.SessionID, host: host}
	b.mu.Lock()
	b.on[x.session] = x.event
	b.mu.Unlock()
	for _, o := range []struct {
		method string
		params any
	}{
		{"Page.enable", none{}}, {"Network.enable", none{}},
		{"Network.setBypassServiceWorker", map[string]any{"bypass": true}},
		{"Fetch.enable", map[string]any{"patterns": []map[string]string{{"urlPattern": "*"}}}},
		{"Emulation.setDeviceMetricsOverride", map[string]any{"width": 1280, "height": 720, "deviceScaleFactor": 1,
			"mobile": false}},
	} {
		if err := x.call(ctx, o.method, o.params, nil); err != nil {
			return nil, err
		}
	}
	return x, nil
}

func (x *tab) call(ctx context.Context, method string, params, out any) error {
	return x.b.call(ctx, x.session, method, params, out)
}

// event answers what the browser asks. It runs in the listener, so it never waits.
func (x *tab) event(r reply) {
	switch r.Method {
	case "Fetch.requestPaused":
		var p struct {
			RequestID    string `json:"requestId"`
			ResourceType string `json:"resourceType"`
			Request      struct{ Method, URL string }
		}
		if json.Unmarshal(r.Params, &p) != nil {
			return
		}
		if x.allowed(p.Request.Method, p.Request.URL, p.ResourceType) {
			_, _ = x.b.send(x.session, "Fetch.continueRequest", map[string]any{"requestId": p.RequestID}, nil)
			return
		}
		if !isRead(p.Request.Method) {
			x.blocked.Add(1)
		}
		_, _ = x.b.send(x.session, "Fetch.failRequest", map[string]any{"requestId": p.RequestID,
			"errorReason": "BlockedByClient"}, nil)
	case "Network.responseReceived":
		var p struct {
			Type     string `json:"type"`
			Response struct{ Status int }
		}
		if json.Unmarshal(r.Params, &p) == nil && p.Type == "Document" {
			x.mu.Lock()
			x.status = p.Response.Status
			x.mu.Unlock()
		}
	case "Page.javascriptDialogOpening": // A question of the page is always answered no.
		_, _ = x.b.send(x.session, "Page.handleJavaScriptDialog", map[string]any{"accept": false}, nil)
	}
}

func isRead(method string) bool { return method == "GET" || method == "HEAD" || method == "OPTIONS" }

// allowed is the only door to the network: reads of the system, the styles and images of other sites, and, while the
// tab enters, the writes to the system.
func (x *tab) allowed(method, address, kind string) bool {
	if strings.HasPrefix(address, "data:") || strings.HasPrefix(address, "blob:") {
		return true
	}
	if hostOf(address) == x.host {
		return x.open.Load() || isRead(method) && x.harmless(address, kind)
	}
	return method == "GET" && slices.Contains([]string{"Stylesheet", "Script", "Font", "Image"}, kind)
}

// passive are the kinds of request that only bring a part of a page.
var passive = []string{"Stylesheet", "Script", "Font", "Image", "Media", "Manifest", "TextTrack", "Preflight"}

// harmless reports whether a read of the system changes nothing. What a page asks for by itself when it opens is part
// of showing it; a page that is opened, and what a button asks for, have to be proven.
func (x *tab) harmless(address, kind string) bool {
	if x.proven == nil || slices.Contains(passive, kind) || kind != "Document" && !x.clicking.Load() {
		return true
	}
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	if x.proven(u.Path) {
		return true
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.avoided == nil {
		x.avoided = map[string]bool{}
	}
	x.avoided[u.Path] = true
	return false
}

// eval runs a function in the page and reads what it returns.
func (x *tab) eval(ctx context.Context, js string, out any) error {
	var r struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct {
			Text      string
			Exception struct{ Description string }
		}
	}
	p := map[string]any{"expression": js, "returnByValue": true, "awaitPromise": true}
	if err := x.call(ctx, "Runtime.evaluate", p, &r); err != nil {
		return err
	}
	if r.ExceptionDetails != nil {
		return errors.New("live: script: " + r.ExceptionDetails.Text + " " + r.ExceptionDetails.Exception.Description)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(r.Result.Value, out)
}

// errNotProven says that the browser refused to open an address.
var errNotProven = errors.New("live: nothing proves that this address only shows a screen")

// visit opens an address and returns its status.
func (x *tab) visit(ctx context.Context, address string) (int, error) {
	x.mu.Lock()
	x.status = 0
	x.mu.Unlock()
	var r struct{ ErrorText string }
	if err := x.call(ctx, "Page.navigate", map[string]any{"url": address}, &r); err != nil {
		return 0, err
	}
	if r.ErrorText == "net::ERR_BLOCKED_BY_CLIENT" {
		return 0, errNotProven
	}
	if r.ErrorText != "" && r.ErrorText != "net::ERR_ABORTED" { // A download aborts the navigation.
		return 0, fmt.Errorf("live: open %s: %s", address, r.ErrorText)
	}
	x.settle(ctx)
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.status, nil
}

const settled = `document.readyState + "|" + document.querySelectorAll("*").length + "|` +
	`" + (document.body ? document.body.innerText.length : 0) + "|" + location.href`

// settle waits until the page stops changing: the client applications draw after the load.
func (x *tab) settle(ctx context.Context) {
	last, same := "", 0
	for range 60 {
		var now string
		if x.eval(ctx, settled, &now) == nil && strings.HasPrefix(now, "complete|") && now == last {
			if same++; same >= 3 {
				return
			}
		} else {
			same = 0
		}
		last = now
		select {
		case <-ctx.Done():
			return
		case <-time.After(80 * time.Millisecond):
		}
	}
}

// blur hides the data of the records and what is written in the inputs.
const blur = `(on => { let s = document.getElementById("bunji-blur"); if (!on) { s && s.remove(); return true }
s = s || document.head.appendChild(document.createElement("style")); s.id = "bunji-blur";
s.textContent = "tbody td, dd, [data-private]{filter:blur(5px)!important} input:not([type=checkbox]):not([type=radio]` +
	`):not([type=submit]):not([type=button]):not(:placeholder-shown),textarea:not(:placeholder-shown)` +
	`{color:transparent!important;text-shadow:0 0 6px #555!important}";
return true })`

func (x *tab) capture(ctx context.Context, full bool) ([]byte, error) {
	if !full {
		if err := x.eval(ctx, blur+"(true)", nil); err != nil {
			return nil, err
		}
		defer func() { _ = x.eval(ctx, blur+"(false)", nil) }()
	}
	var r struct{ Data string }
	if err := x.call(ctx, "Page.captureScreenshot", map[string]any{"format": "png"}, &r); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(r.Data)
}
