package chrome

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
)

// Image is the headless Chromium of the exploration, pinned by digest (version 156.0.8078.12).
const Image = "chromedp/headless-shell:156.0.8078.12@sha256:" +
	"f70908c8020555a3bf89a070140913b443a03ead28c1a66563c3912a3b32b08d"

// EnvTestChromium names a local Chromium binary for tests. CI and production leave it unset.
const EnvTestChromium = "BUNJI_TEST_CHROMIUM"

// disabledFeatures turns off the automatic upgrade of navigations to HTTPS: the sandbox serves
// plain HTTP.
const disabledFeatures = "--disable-features=HttpsUpgrades,HttpsFirstBalancedModeAutoEnable"

// closedBrowser makes the browser send everything to a proxy that does not exist, except the private addresses of
// the sandbox: the pages of the system cannot reach external hosts, by name or by address. The image expands its
// arguments without quotes, so they carry no spaces.
var closedBrowser = []string{"--proxy-server=http://127.0.0.1:9",
	"--proxy-bypass-list=10.0.0.0/8;172.16.0.0/12;192.168.0.0/16"}

// privateRanges are the addresses of the sandbox, reached without a proxy.
const privateRanges = "10.0.0.0/8;172.16.0.0/12;192.168.0.0/16"

// closedFlags are the network flags of a browser in a closed sandbox. With an entry point (D-18) everything goes
// through it, the loopback included ("<-loopback>" drops the implicit bypass), so the browser opens the host
// address of the system; the entry point opens no tunnel, so HTTPS to the Internet still fails. Without one, the
// browser sends everything to a proxy that does not exist. The simulated login providers are reached directly, at the
// address of the simulators, and only the certificates that their authority signs are accepted.
func closedFlags(t Target) []string {
	if t.Proxy == "" {
		return closedBrowser
	}
	bypass := append([]string{"<-loopback>", privateRanges}, slices.Sorted(maps.Keys(t.Hosts))...)
	flags := []string{"--proxy-server=" + t.Proxy, "--proxy-bypass-list=" + strings.Join(bypass, ";")}
	if t.AuthorityKey != "" {
		// Chrome only honors the list with a user data folder of its own.
		flags = append(flags, "--ignore-certificate-errors-spki-list="+t.AuthorityKey, "--user-data-dir=/tmp/bunji")
	}
	return flags
}

// devtoolsPort is the DevTools port the image publishes.
const devtoolsPort = "9222"

// hostNetwork is the Docker host network: the browser shares the network of the host, as tests
// that serve pages on 127.0.0.1 need; DevTools is then on 127.0.0.1:9222.
const hostNetwork = "host"

// Target tells a launcher where the system answers.
type Target = explore.Target

// Launched is a started browser; it implements explore.Session.
type Launched struct {
	browser *Browser
	baseURL string
	stop    func(ctx context.Context) error
}

var _ explore.Session = (*Launched)(nil)

// Open opens a tab of the browser.
func (l *Launched) Open(ctx context.Context) (explore.Tab, error) { return l.browser.Open(ctx) }

// BaseURL is the address of the system for this browser.
func (l *Launched) BaseURL() string { return l.baseURL }

// Close stops the browser and removes what the launcher started.
func (l *Launched) Close(ctx context.Context) error {
	l.browser.Close()
	if l.stop == nil {
		return nil
	}
	return l.stop(ctx)
}

var (
	_ explore.Launcher = LocalLauncher{}
	_ explore.Launcher = ContainerLauncher{}
)

// LocalLauncher runs a local Chromium binary, headless and without the sandbox of Chromium, which
// needs privileges a container lacks. The browser reaches the system on the host.
type LocalLauncher struct {
	ExecPath string
	Options  Options
}

// Launch implements Launcher.
func (l LocalLauncher) Launch(ctx context.Context, t Target) (explore.Session, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(l.ExecPath), chromedp.NoSandbox,
		chromedp.Headless, chromedp.WindowSize(viewportWidth, viewportHeight),
		chromedp.Flag("disable-features", "HttpsUpgrades,HttpsFirstBalancedModeAutoEnable"))
	allocCtx, cancel := chromedp.NewExecAllocator(context.WithoutCancel(ctx), opts...)
	b, err := NewBrowser(allocCtx, l.Options)
	if err != nil {
		cancel()
		return nil, err
	}
	return &Launched{browser: b, baseURL: t.HostURL, stop: func(context.Context) error {
		cancel()
		return nil
	}}, nil
}

// ContainerLauncher runs Image on the network of the sandbox and connects to it through a port
// published on 127.0.0.1. The browser reaches the system by service name, as a user of the
// sandbox would.
type ContainerLauncher struct {
	// Image defaults to Image.
	Image string
	// Commander runs docker; nil means sandbox.ExecCommander.
	Commander sandbox.Commander
	// Options configure the browser.
	Options Options
	// StartTimeout bounds the wait for DevTools; 0 means one minute.
	StartTimeout time.Duration
}

// Launch implements Launcher.
func (l ContainerLauncher) Launch(ctx context.Context, t Target) (explore.Session, error) {
	if err := checkTarget(t); err != nil {
		return nil, err
	}
	cmd := l.Commander
	if cmd == nil {
		cmd = sandbox.ExecCommander{}
	}
	name, err := containerName()
	if err != nil {
		return nil, err
	}
	docker := func(ctx context.Context, args ...string) (string, error) {
		return cmd.Run(ctx, sandbox.Cmd{Name: "docker", Args: args})
	}
	remove := func(ctx context.Context) error {
		if out, err := docker(context.WithoutCancel(ctx), "rm", "-f", name); err != nil {
			return fmt.Errorf("chrome: remove %s: %w: %s", name, err, strings.TrimSpace(out))
		}
		return nil
	}
	if err := l.start(ctx, docker, name, t); err != nil {
		return nil, err
	}
	base, err := baseOf(ctx, docker, name, t)
	if err != nil {
		return nil, errors.Join(err, remove(ctx))
	}
	b, err := l.connect(ctx, docker, name, t.Network == hostNetwork)
	if err != nil {
		return nil, errors.Join(err, remove(ctx))
	}
	return &Launched{browser: b, baseURL: base, stop: remove}, nil
}

func checkTarget(t Target) error {
	if t.Network == "" || (t.InternalURL == "" && t.Proxy == "") || (t.Proxy != "" && t.HostURL == "") {
		return fmt.Errorf("%w: container browser needs the sandbox network and internal URL", explore.ErrBrowser)
	}
	return nil
}

// start runs the browser container. The closed network of the sandbox cannot publish ports: the browser starts on
// the entry network, with the network flags of closedFlags, and is connected to the sandbox afterwards.
func (l ContainerLauncher) start(ctx context.Context, docker func(context.Context, ...string) (string, error),
	name string, t Target) error {
	image := l.Image
	if image == "" {
		image = Image
	}
	flags := []string{disabledFeatures}
	network := t.Network
	if t.Entry != "" {
		network = t.Entry
		flags = append(flags, closedFlags(t)...)
	}
	args := []string{"run", "-d", "--rm", "--name", name, "--network", network, "--shm-size", "512m"}
	for _, h := range slices.Sorted(maps.Keys(t.Hosts)) {
		args = append(args, "--add-host", h+":"+t.Hosts[h])
	}
	if t.Network != hostNetwork {
		args = append(args, "-p", "127.0.0.1::"+devtoolsPort)
	}
	if out, err := docker(ctx, append(append(args, image), flags...)...); err != nil {
		return fmt.Errorf("%w: start %s: %w: %s", explore.ErrBrowser, image, err, strings.TrimSpace(out))
	}
	if t.Entry == "" {
		return nil
	}
	if out, err := docker(ctx, "network", "connect", t.Network, name); err != nil {
		_, _ = docker(context.WithoutCancel(ctx), "rm", "-f", name)
		return fmt.Errorf("%w: connect %s to %s: %w: %s", explore.ErrBrowser, name, t.Network, err,
			strings.TrimSpace(out))
	}
	return nil
}

// baseOf is the address the browser opens: the host address through the entry point (D-18), or the address of the
// web service on the sandbox network.
func baseOf(ctx context.Context, docker func(context.Context, ...string) (string, error), name string,
	t Target) (string, error) {
	if t.Proxy != "" {
		return t.HostURL, nil
	}
	return resolveBase(ctx, docker, name, t.InternalURL)
}

// resolveBase replaces the service name of base by its address on the network, resolved inside
// the browser container. Chromium forces HTTPS on names under an HSTS-preloaded top-level domain,
// and a service called "app" or "dev" is one of them, so the browser must use the address.
func resolveBase(ctx context.Context, docker func(context.Context, ...string) (string, error), container,
	base string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("%w: internal URL %q: %w", explore.ErrBrowser, base, err)
	}
	if net.ParseIP(u.Hostname()) != nil || u.Hostname() == "localhost" {
		return base, nil
	}
	out, err := docker(ctx, "exec", container, "getent", "hosts", u.Hostname())
	fields := strings.Fields(out)
	if err != nil || len(fields) == 0 {
		return "", fmt.Errorf("%w: resolve %s on the sandbox network: %v: %s", explore.ErrBrowser, u.Hostname(), err,
			strings.TrimSpace(out))
	}
	u.Host = net.JoinHostPort(fields[0], u.Port())
	return u.String(), nil
}

// connect finds the published DevTools port, waits until it answers and starts the browser.
func (l ContainerLauncher) connect(ctx context.Context, docker func(context.Context, ...string) (string, error),
	name string, host bool) (*Browser, error) {
	addr := "127.0.0.1:" + devtoolsPort
	if !host {
		out, err := docker(ctx, "port", name, devtoolsPort)
		if err != nil {
			return nil, fmt.Errorf("%w: port of %s: %w", explore.ErrBrowser, name, err)
		}
		addr = strings.TrimSpace(strings.Split(strings.TrimSpace(out), "\n")[0])
	}
	timeout := l.StartTimeout
	if timeout <= 0 {
		timeout = time.Minute
	}
	if err := waitDevTools(ctx, "http://"+addr+"/json/version", timeout); err != nil {
		return nil, err
	}
	allocCtx, cancel := remote.NewAllocator(context.WithoutCancel(ctx), "http://"+addr)
	b, err := NewBrowser(allocCtx, l.Options)
	if err != nil {
		cancel()
		return nil, err
	}
	inner := b.cancel
	b.cancel = func() {
		inner()
		cancel()
	}
	return b, nil
}

// waitDevTools polls url until DevTools answers or timeout passes.
func waitDevTools(ctx context.Context, url string, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return fmt.Errorf("%w: devtools request: %w", explore.ErrBrowser, err)
		}
		if resp, err := http.DefaultClient.Do(req); err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: devtools at %s did not answer: %w", explore.ErrBrowser, url, ctx.Err())
		case <-tick.C:
		}
	}
}

func containerName() (string, error) {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("chrome: container name: %w", err)
	}
	return "bunji-chrome-" + hex.EncodeToString(buf), nil
}
