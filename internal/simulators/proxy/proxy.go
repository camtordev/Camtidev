// Package proxy is the outbound proxy of the sandbox. It receives the connections that the DNS redirected, terminates
// TLS with a certificate of the project's authority chosen by SNI, and answers from the simulator of the host. A host
// without simulator gets a controlled 502 and a log entry, never a real connection.
package proxy

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/simulators/ca"
	"github.com/camtordev/bunji/internal/simulators/catalog"
)

// Config configures a Proxy.
type Config struct {
	HTTPAddr  string
	HTTPSAddr string
	Catalog   *catalog.Catalog
	CA        *ca.Authority
	Log       *Log
	Now       func() time.Time
	// Captures keeps the requests of routes with capture; nil creates a private store.
	Captures *Captures
	// Components maps the component names used by routes with forward to their base URL.
	Components map[string]string
	// HTTPClient makes the webhook calls; nil uses a client with a short timeout.
	HTTPClient *http.Client
}

// Proxy serves HTTP and HTTPS.
type Proxy struct {
	cfg     Config
	servers []*http.Server
	httpLn  net.Listener
	httpsLn net.Listener
}

// Start binds both listeners and serves in the background.
func Start(ctx context.Context, cfg Config) (*Proxy, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Captures == nil {
		cfg.Captures = NewCaptures()
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 10 * time.Second}
	}
	p := &Proxy{cfg: cfg}
	var lc net.ListenConfig
	var err error
	if p.httpLn, err = lc.Listen(ctx, "tcp", cfg.HTTPAddr); err != nil {
		return nil, fmt.Errorf("proxy: listen %s: %w", cfg.HTTPAddr, err)
	}
	if p.httpsLn, err = lc.Listen(ctx, "tcp", cfg.HTTPSAddr); err != nil {
		_ = p.httpLn.Close()
		return nil, fmt.Errorf("proxy: listen %s: %w", cfg.HTTPSAddr, err)
	}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: p.certificate}
	p.serve(p.httpLn, nil)
	p.serve(p.httpsLn, tlsCfg)
	return p, nil
}

func (p *Proxy) serve(ln net.Listener, tlsCfg *tls.Config) {
	if tlsCfg != nil {
		ln = tls.NewListener(ln, tlsCfg)
	}
	srv := &http.Server{Handler: http.HandlerFunc(p.handle), ReadHeaderTimeout: 10 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0)}
	p.servers = append(p.servers, srv)
	go func() { _ = srv.Serve(ln) }()
}

// Captures returns the store of captured requests.
func (p *Proxy) Captures() *Captures { return p.cfg.Captures }

// HTTPAddr returns the bound address of the plain HTTP listener.
func (p *Proxy) HTTPAddr() string { return p.httpLn.Addr().String() }

// HTTPSAddr returns the bound address of the TLS listener.
func (p *Proxy) HTTPSAddr() string { return p.httpsLn.Addr().String() }

// Stop closes both servers.
func (p *Proxy) Stop(ctx context.Context) error {
	var first error
	for _, s := range p.servers {
		if err := s.Shutdown(ctx); err != nil && first == nil {
			first = fmt.Errorf("proxy: stop: %w", err)
		}
	}
	return first
}

func (p *Proxy) certificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	name := hello.ServerName
	if name == "" {
		name = "localhost"
	}
	return p.cfg.CA.Leaf(strings.ToLower(name))
}

func entryOf(host string, r *http.Request, sim *catalog.Simulator) Entry {
	e := Entry{Host: hostOnly(host), Method: r.Method, Path: r.URL.Path, Simulator: NoSimulator}
	if sim != nil {
		e.Simulator = sim.ID
	}
	return e
}

func hostOnly(h string) string {
	if host, _, err := net.SplitHostPort(h); err == nil {
		return strings.ToLower(host)
	}
	return strings.ToLower(h)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "source": "bunji-simulators"})
}
