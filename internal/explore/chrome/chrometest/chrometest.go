// Package chrometest chooses the browser of the integration and acceptance tests: the local
// Chromium named by chrome.EnvTestChromium when it is set (sessions without the image), or the
// pinned container image otherwise (CI).
package chrometest

import (
	"os"
	"time"

	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/explore/chrome"
)

// Launcher returns the launcher of the tests with opts; a zero PageTimeout means 15 seconds.
func Launcher(opts chrome.Options) explore.Launcher {
	if opts.PageTimeout == 0 {
		opts.PageTimeout = 15 * time.Second
	}
	if path := os.Getenv(chrome.EnvTestChromium); path != "" {
		return chrome.LocalLauncher{ExecPath: path, Options: opts}
	}
	return chrome.ContainerLauncher{Options: opts}
}

// HostTarget is the target of pages served on 127.0.0.1 by the test itself: the container
// browser joins the host network to reach them.
func HostTarget(url string) explore.Target {
	return explore.Target{HostURL: url, Network: "host", InternalURL: url}
}
