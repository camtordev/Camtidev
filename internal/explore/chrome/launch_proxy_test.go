package chrome_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/chrome"
)

// D-18 (BL-008): in a closed sandbox the browser uses the entry point as its proxy, the loopback included, and opens
// the host address of the system; the address of the container is not resolved. A Django app whose ALLOWED_HOSTS
// lists 127.0.0.1 answered 400 to the container address and answers 200 this way.
func TestEJE09_BrowserReachesTheSystemThroughItsEntryPoint(t *testing.T) {
	d := &dockerLog{}
	l := chrome.ContainerLauncher{Commander: d, StartTimeout: 50 * time.Millisecond}

	_, err := l.Launch(context.Background(), explore.Target{Network: "p_sandbox", Entry: "p_edge",
		InternalURL: "http://app:8000", HostURL: "http://127.0.0.1:32768", Proxy: "http://gateway:80"})

	require.Error(t, err, "nothing answers on the DevTools port of the fake")
	require.NotEmpty(t, d.cmds)
	assert.Contains(t, d.cmds[0], "--network p_edge")
	assert.Contains(t, d.cmds[0], "--proxy-server=http://gateway:80")
	assert.Contains(t, d.cmds[0], "--proxy-bypass-list=<-loopback>;10.0.0.0/8;172.16.0.0/12;192.168.0.0/16")
	assert.NotContains(t, d.cmds[0], "127.0.0.1:9 ", "not the proxy that does not exist")
	for _, c := range d.cmds {
		assert.False(t, strings.HasPrefix(c, "exec"), "the container address is not resolved: %s", c)
	}
}

// D-18: a proxy without the host address to open is a wrong target.
func TestEJE09_ProxyNeedsTheHostAddress(t *testing.T) {
	_, err := chrome.ContainerLauncher{Commander: &dockerLog{}}.Launch(context.Background(),
		explore.Target{Network: "p_sandbox", Entry: "p_edge", Proxy: "http://gateway:80"})
	assert.ErrorIs(t, err, explore.ErrBrowser)
}
