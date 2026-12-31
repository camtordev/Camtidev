package live

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrNoBrowser is the error of a computer without Chrome, Chromium or Edge.
var ErrNoBrowser = errors.New("live: no browser was found; install Chrome or give its path")

// callTime is how long the browser has to answer one order.
const callTime = 30 * time.Second

var browserNames = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome",
	"brave-browser", "brave",
	"microsoft-edge", "msedge",
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	`C:\Program Files\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`}

func findBrowser(given string) (string, error) {
	names := browserNames
	if given != "" {
		names = []string{given}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p, nil
		}
	}
	return "", ErrNoBrowser
}

type reply struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Message string `json:"message"`
	} `json:"error"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
	Session string          `json:"sessionId"`
}

// browser is a headless Chrome of its own, with an empty profile that is deleted at the end.
type browser struct {
	cmd     *exec.Cmd
	dir     string
	ws      *socket
	next    atomic.Int64
	mu      sync.Mutex
	waiting map[int64]chan reply
	on      map[string]func(reply) // on are the listeners by session.
	done    chan struct{}
}

var listening = regexp.MustCompile(`DevTools listening on (ws://\S+)`)

func launch(ctx context.Context, given string) (*browser, error) {
	bin, err := findBrowser(given)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "bunji-browser-")
	if err != nil {
		return nil, fmt.Errorf("live: profile of the browser: %w", err)
	}
	args := []string{"--headless=new", "--remote-debugging-port=0", "--user-data-dir=" + dir, "--no-first-run",
		"--hide-scrollbars",
		"--no-default-browser-check", "--disable-background-networking", "--disable-sync",
		"--disable-component-update", "--window-size=1280,720"}
	if os.Geteuid() == 0 { // Chrome does not start its sandbox as root, which is common in containers.
		args = append(args, "--no-sandbox")
	}
	b := &browser{cmd: exec.CommandContext(ctx, bin, append(args, "about:blank")...), dir: dir,
		waiting: map[int64]chan reply{},
		on:      map[string]func(reply){}, done: make(chan struct{})}
	stderr, err := b.cmd.StderrPipe()
	if err == nil {
		err = b.cmd.Start()
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("live: start the browser: %w", err)
	}
	addr := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stderr)
		for s.Scan() {
			if m := listening.FindStringSubmatch(s.Text()); m != nil {
				addr <- m[1]
			}
		}
		close(addr)
	}()
	select {
	case a, ok := <-addr:
		if ok {
			b.ws, err = dial(ctx, a)
		} else {
			err = errors.New("live: the browser closed when it started")
		}
	case <-time.After(callTime):
		err = errors.New("live: the browser did not start")
	}
	if err != nil {
		b.close()
		return nil, err
	}
	go b.listen()
	return b, nil
}

func (b *browser) close() {
	if b.ws != nil {
		_ = b.ws.conn.Close()
	}
	_ = b.cmd.Process.Kill()
	_ = b.cmd.Wait()
	for range 10 { // Chrome can still be writing its profile.
		if os.RemoveAll(filepath.Clean(b.dir)) == nil {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (b *browser) listen() {
	defer close(b.done)
	for {
		data, err := b.ws.read()
		if err != nil {
			return
		}
		var r reply
		if json.Unmarshal(data, &r) != nil {
			continue
		}
		b.mu.Lock()
		c, f := b.waiting[r.ID], b.on[r.Session]
		delete(b.waiting, r.ID)
		b.mu.Unlock()
		if r.ID != 0 && c != nil {
			c <- r
		} else if r.Method != "" && f != nil {
			f(r)
		}
	}
}

// send gives an order without waiting for its answer.
func (b *browser) send(session, method string, params any, c chan reply) (int64, error) {
	id := b.next.Add(1)
	msg := map[string]any{"id": id, "method": method, "params": params}
	if session != "" {
		msg["sessionId"] = session
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return id, fmt.Errorf("live: %s: %w", method, err)
	}
	if c != nil {
		b.mu.Lock()
		b.waiting[id] = c
		b.mu.Unlock()
	}
	return id, b.ws.write(1, data)
}

func (b *browser) call(ctx context.Context, session, method string, params, out any) error {
	c := make(chan reply, 1)
	id, err := b.send(session, method, params, c)
	if err != nil {
		return fmt.Errorf("live: %s: %w", method, err)
	}
	defer func() {
		b.mu.Lock()
		delete(b.waiting, id)
		b.mu.Unlock()
	}()
	select {
	case r := <-c:
		if r.Error != nil {
			return fmt.Errorf("live: %s: %s", method, r.Error.Message)
		}
		if out != nil {
			return json.Unmarshal(r.Result, out)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-b.done:
		return errors.New("live: the browser closed")
	case <-time.After(callTime):
		return fmt.Errorf("live: %s: the browser did not answer", method)
	}
}

func hostOf(raw string) string {
	_, rest, ok := strings.Cut(raw, "://")
	if !ok {
		return ""
	}
	h, _, _ := strings.Cut(rest, "/")
	if i := strings.LastIndexByte(h, ':'); i > strings.LastIndexByte(h, ']') {
		h = h[:i]
	}
	return h
}
