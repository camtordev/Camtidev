package chrome_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// dockerLog is a Commander that records the docker commands and answers the ones the launcher needs.
type dockerLog struct {
	mu   sync.Mutex
	cmds []string
}

func (d *dockerLog) Run(_ context.Context, c sandbox.Cmd) (string, error) {
	line := strings.Join(c.Args, " ")
	d.mu.Lock()
	d.cmds = append(d.cmds, line)
	d.mu.Unlock()
	switch {
	case strings.HasPrefix(line, "exec"):
		return "10.0.0.5 app\n", nil
	case strings.HasPrefix(line, "port"):
		return "127.0.0.1:1\n", nil
	}
	return "", nil
}

// TestEJE09_BrowserOfAClosedSandboxStartsOnTheEntryNetwork: a closed network cannot publish ports, so the browser
// starts on the entry network, with external hosts blocked, and is connected to the closed network afterwards.
func TestEJE09_BrowserOfAClosedSandboxStartsOnTheEntryNetwork(t *testing.T) {
	d := &dockerLog{}
	l := chrome.ContainerLauncher{Commander: d, StartTimeout: 50 * time.Millisecond}

	_, err := l.Launch(context.Background(), explore.Target{Network: "p_sandbox", Entry: "p_edge",
		InternalURL: "http://app:3000"})

	require.Error(t, err, "nothing answers on the DevTools port of the fake")
	require.GreaterOrEqual(t, len(d.cmds), 3)
	assert.Contains(t, d.cmds[0], "--network p_edge")
	assert.Contains(t, d.cmds[0], "-p 127.0.0.1::9222")
	assert.Contains(t, d.cmds[0], "--proxy-server=http://127.0.0.1:9")
	assert.Contains(t, d.cmds[0], "--proxy-bypass-list=10.0.0.0/8;172.16.0.0/12;192.168.0.0/16")
	assert.Regexp(t, `^network connect p_sandbox bunji-chrome-`, d.cmds[1])
}
