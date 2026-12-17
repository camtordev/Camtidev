package simulators

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/camtordev/bunji/internal/simulators/ca"
	"github.com/camtordev/bunji/internal/simulators/catalog"
	"github.com/camtordev/bunji/internal/simulators/dns"
	"github.com/camtordev/bunji/internal/simulators/proxy"
)

// LogFile is the name of the request log inside the simulators directory.
const LogFile = "log.jsonl"

// Options configures a Manager. Addresses default to the ones used inside the sandbox network.
type Options struct {
	// Dir is the simulators directory of the workspace: the authority goes in Dir/ca, the log in Dir/log.jsonl.
	Dir     string
	Catalog *catalog.Catalog
	Now     func() time.Time
	// ProxyIP is what external names resolve to.
	ProxyIP net.IP
	// DNSAddr, HTTPAddr and HTTPSAddr are the listen addresses; defaults ":53", ":80" and ":443".
	DNSAddr, HTTPAddr, HTTPSAddr string
	// Upstream resolves the names internal to the system (Docker's 127.0.0.11:53).
	Upstream string
	// Components maps the component names that routes forward to (oidc, s3) to their base URL.
	Components map[string]string
}

// Network is what the execution stage needs to point the containers to the simulators.
type Network struct {
	// DNS is the address of the DNS server; containers get it as their only resolver.
	DNS string
	// ProxyIP is the address every external host resolves to.
	ProxyIP net.IP
	// CAPEM is the certificate containers and the exploration browser must trust.
	CAPEM []byte
	// CADir is the directory holding the authority files.
	CADir string
}

// Manager runs the DNS, the proxy and the authority of a project.
type Manager struct {
	opts  Options
	dns   *dns.Server
	proxy *proxy.Proxy
	log   *proxy.Log
	caps  *proxy.Captures
	file  *os.File
}

// New validates options and creates a Manager; nothing runs until Start.
func New(opts Options) (*Manager, error) {
	if opts.Dir == "" || opts.Catalog == nil || opts.ProxyIP == nil {
		return nil, errors.New("simulators: dir, catalog and proxy ip are required")
	}
	if opts.DNSAddr == "" {
		opts.DNSAddr = ":53"
	}
	if opts.HTTPAddr == "" {
		opts.HTTPAddr = ":80"
	}
	if opts.HTTPSAddr == "" {
		opts.HTTPSAddr = ":443"
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Manager{opts: opts}, nil
}

// Start creates (or reuses) the authority and starts the proxy and the DNS.
func (m *Manager) Start(ctx context.Context) (Network, error) {
	caDir := filepath.Join(m.opts.Dir, "ca")
	authority, err := ca.Load(caDir, m.opts.Now)
	if err != nil {
		if authority, err = ca.Generate(caDir, m.opts.Now); err != nil {
			return Network{}, fmt.Errorf("simulators: %w", err)
		}
	}
	f, err := os.OpenFile(filepath.Join(m.opts.Dir, LogFile), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return Network{}, fmt.Errorf("simulators: open log: %w", err)
	}
	m.file, m.log, m.caps = f, proxy.NewLog(f), proxy.NewCaptures()
	m.proxy, err = proxy.Start(ctx, proxy.Config{HTTPAddr: m.opts.HTTPAddr, HTTPSAddr: m.opts.HTTPSAddr,
		Catalog: m.opts.Catalog, CA: authority, Log: m.log, Now: m.opts.Now,
		Captures: m.caps, Components: m.opts.Components})
	if err != nil {
		_ = f.Close()
		return Network{}, fmt.Errorf("simulators: %w", err)
	}
	m.dns, err = dns.Start(ctx, dns.Config{Addr: m.opts.DNSAddr, ProxyIP: m.opts.ProxyIP, Upstream: m.opts.Upstream})
	if err != nil {
		_ = m.proxy.Stop(ctx)
		_ = f.Close()
		return Network{}, fmt.Errorf("simulators: %w", err)
	}
	return Network{DNS: m.dns.Addr(), ProxyIP: m.opts.ProxyIP, CAPEM: authority.CertPEM(), CADir: caDir}, nil
}

// Log returns the requests seen so far.
func (m *Manager) Log() []proxy.Entry {
	if m.log == nil {
		return nil
	}
	return m.log.Entries()
}

// Captures returns the requests that routes kept, by simulator (the SMS of Twilio, for example).
func (m *Manager) Captures() *proxy.Captures { return m.caps }

// Unavailable returns the hosts that were called and have no simulator, sorted and without repeats. Each one is an
// integration that is not available in the replica (CA-SIM-05.3).
func (m *Manager) Unavailable() []string {
	set := map[string]bool{}
	for _, e := range m.Log() {
		if e.Simulator == proxy.NoSimulator {
			set[e.Host] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// ProxyAddrs returns the bound HTTP and HTTPS addresses (useful when listening on port 0).
func (m *Manager) ProxyAddrs() (httpAddr, httpsAddr string) {
	return m.proxy.HTTPAddr(), m.proxy.HTTPSAddr()
}

// Stop shuts everything down; it is safe to call after a failed Start.
func (m *Manager) Stop(ctx context.Context) error {
	var errs []error
	if m.dns != nil {
		errs = append(errs, m.dns.Stop())
	}
	if m.proxy != nil {
		errs = append(errs, m.proxy.Stop(ctx))
	}
	if m.file != nil {
		errs = append(errs, m.file.Close())
	}
	return errors.Join(errs...)
}

// DefaultComponents are the services of the sandbox that routes forward to: the login provider simulator and the S3
// compatible storage, at the names and ports the sandbox gives them.
func DefaultComponents() map[string]string {
	return map[string]string{"oidc": "http://oidc:8080", "s3": "http://s3:9090"}
}
