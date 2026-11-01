//go:build acceptance

package replica_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/explore/chrome"
)

// browser is a Chromium tab for the acceptance tests: the local binary named by
// CAMTIDEV_TEST_CHROMIUM (sessions) or the pinned image on the host network (CI).
type browser struct {
	t   *testing.T
	ctx context.Context

	mu     sync.Mutex
	errors []string
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	var alloc context.Context
	var cancelAlloc context.CancelFunc
	if path := os.Getenv(chrome.EnvTestChromium); path != "" {
		opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path), chromedp.NoSandbox,
			chromedp.Headless, chromedp.WindowSize(1280, 900),
			chromedp.Flag("disable-features", "HttpsUpgrades,HttpsFirstBalancedModeAutoEnable"))
		alloc, cancelAlloc = chromedp.NewExecAllocator(context.Background(), opts...)
	} else {
		alloc, cancelAlloc = remote.NewAllocator(context.Background(), containerBrowser(t))
	}
	ctx, cancel := chromedp.NewContext(alloc)
	t.Cleanup(func() {
		cancel()
		cancelAlloc()
	})
	b := &browser{t: t, ctx: ctx}
	require.NoError(t, chromedp.Do(ctx))
	go b.listen()
	return b
}

// containerBrowser starts the pinned headless-shell image on the host network and returns its
// DevTools URL; the container is removed when the test ends.
func containerBrowser(t *testing.T) string {
	t.Helper()
	name := fmt.Sprintf("camtidev-replica-test-%d", time.Now().UnixNano())
	out, err := exec.Command("docker", "run", "-d", "--rm", "--name", name, "--network", "host", "--shm-size", "512m",
		chrome.Image, "--disable-features=HttpsUpgrades,HttpsFirstBalancedModeAutoEnable").CombinedOutput()
	require.NoError(t, err, string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", name).Run() })
	url := "http://127.0.0.1:9222"
	require.Eventually(t, func() bool {
		resp, err := http.Get(url + "/json/version")
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, time.Minute, 200*time.Millisecond)
	return url
}

// listen records the console errors, uncaught exceptions and browser log errors of the pages.
func (b *browser) listen() {
	for m, err := range chromedp.Console(b.ctx) {
		if err != nil {
			return
		}
		// The favicon is requested by the browser itself, once per origin and at its own pace.
		if (m.Type != chromedp.ConsoleError && m.Type != chromedp.ConsoleException) ||
			strings.HasSuffix(m.URL, "/favicon.ico") {
			continue
		}
		b.mu.Lock()
		b.errors = append(b.errors, m.String()+" "+m.URL)
		b.mu.Unlock()
	}
}

// takeErrors returns the errors recorded since the last call, with hosts replaced by HOST.
func (b *browser) takeErrors(hosts ...string) []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]string, 0, len(b.errors))
	for _, e := range b.errors {
		for _, h := range hosts {
			e = strings.ReplaceAll(e, h, "HOST")
		}
		out = append(out, e)
	}
	b.errors = nil
	slices.Sort(out)
	return slices.Compact(out)
}

func (b *browser) run(actions ...chromedp.Action[chromedp.Void]) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, 45*time.Second)
	defer cancel()
	require.NoError(b.t, chromedp.Do(ctx, actions...))
}

// open navigates and waits for the page and the widget to load.
func (b *browser) open(url string) {
	b.t.Helper()
	b.run(chromedp.Navigate(url), chromedp.WaitReady(chromedp.CSS("body")))
}

// eval runs a script and decodes its JSON result into out, when out is not nil.
func (b *browser) eval(script string, out any) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.ctx, 45*time.Second)
	defer cancel()
	raw, err := chromedp.Run(ctx, chromedp.Evaluate[json.RawMessage]("JSON.stringify(("+script+") ?? null)"))
	require.NoError(b.t, err, script)
	if out == nil {
		return
	}
	var text string
	require.NoError(b.t, json.Unmarshal(raw, &text), string(raw))
	require.NoError(b.t, json.Unmarshal([]byte(text), out), text)
}

// waitFor polls a boolean script until it is true.
func (b *browser) waitFor(script, what string) {
	b.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var ok bool
		b.eval(script, &ok)
		if ok {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	var page string
	b.eval(`document.location.href + "\n" + (document.getElementById("camtidev-root")?.shadowRoot?.innerHTML ?? "")`,
		&page)
	b.t.Fatalf("timed out waiting for %s\n%s", what, page)
}

// shadow is the expression of the widget shadow root.
const shadow = `document.getElementById("camtidev-root")?.shadowRoot`

// widget returns the text of the widget element matching the data-ctd value, or "".
func (b *browser) widget(name string) string {
	b.t.Helper()
	var text string
	b.eval(fmt.Sprintf(`%s?.querySelector('[data-ctd=%q]')?.textContent ?? ""`, shadow, name), &text)
	return text
}

// ask writes a question in the widget, sends it and waits for a new answer; it returns the answer
// element HTML and its kind.
func (b *browser) ask(question string) (string, string) {
	b.t.Helper()
	var before int
	b.eval(shadow+`.querySelectorAll('[data-ctd=answer]').length`, &before)
	q, err := json.Marshal(question)
	require.NoError(b.t, err)
	b.eval(fmt.Sprintf(`(() => { const r = %s; const i = r.querySelector('[data-ctd=input]');
		i.value = %s; i.dispatchEvent(new Event('input', {bubbles: true}));
		r.querySelector('[data-ctd=send]').click(); return true })()`, shadow, q), nil)
	b.waitFor(fmt.Sprintf(`%s.querySelectorAll('[data-ctd=answer]').length > %d`, shadow, before), "answer")
	var res struct{ HTML, Kind string }
	b.eval(shadow+`.querySelectorAll('[data-ctd=answer]') && (() => { const all = `+shadow+
		`.querySelectorAll('[data-ctd=answer]'); const a = all[all.length - 1];
		return {HTML: a.innerHTML, Kind: a.dataset.kind} })()`, &res)
	return res.HTML, res.Kind
}
