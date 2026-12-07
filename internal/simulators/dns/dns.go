// Package dns is the DNS server of the sandbox: names internal to the system go to the Docker resolver and every
// external name resolves to the simulator proxy, so no call can leave the sandbox (HU-SIM-01).
package dns

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	mdns "github.com/miekg/dns"
)

// Config configures a Server.
type Config struct {
	// Addr is the address to listen on (UDP), for example "0.0.0.0:53".
	Addr string
	// ProxyIP is the address every external host resolves to.
	ProxyIP net.IP
	// Upstream is the resolver for internal names, normally Docker's 127.0.0.11:53. Empty answers them NXDOMAIN.
	Upstream string
	// Internal tells whether a name belongs to the system; nil uses IsInternal.
	Internal func(name string) bool
}

// IsInternal is the default rule: a name without dots (a Docker service) or under .internal, .local or .localhost.
func IsInternal(name string) bool {
	n := strings.TrimSuffix(strings.ToLower(name), ".")
	if !strings.Contains(n, ".") {
		return true
	}
	for _, suffix := range []string{".internal", ".local", ".localhost"} {
		if strings.HasSuffix(n, suffix) {
			return true
		}
	}
	return false
}

// Server answers DNS queries.
type Server struct {
	cfg Config
	srv *mdns.Server
}

// Start listens and serves until Stop. It returns once the socket is bound.
func Start(ctx context.Context, cfg Config) (*Server, error) {
	if cfg.Internal == nil {
		cfg.Internal = IsInternal
	}
	if cfg.ProxyIP == nil {
		return nil, fmt.Errorf("dns: proxy ip is required")
	}
	pc, err := (&net.ListenConfig{}).ListenPacket(ctx, "udp", cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("dns: listen %s: %w", cfg.Addr, err)
	}
	s := &Server{cfg: cfg}
	started := make(chan struct{})
	s.srv = &mdns.Server{PacketConn: pc, Handler: mdns.HandlerFunc(s.handle),
		NotifyStartedFunc: func() { close(started) }}
	go func() { _ = s.srv.ActivateAndServe() }()
	select {
	case <-started:
	case <-ctx.Done():
		_ = pc.Close()
		return nil, fmt.Errorf("dns: start: %w", ctx.Err())
	}
	return s, nil
}

// Addr returns the address the server listens on.
func (s *Server) Addr() string { return s.srv.PacketConn.LocalAddr().String() }

// Stop shuts the server down.
func (s *Server) Stop() error {
	if err := s.srv.Shutdown(); err != nil {
		return fmt.Errorf("dns: stop: %w", err)
	}
	return nil
}

func (s *Server) handle(w mdns.ResponseWriter, req *mdns.Msg) {
	if len(req.Question) == 0 {
		_ = w.WriteMsg(new(mdns.Msg).SetRcode(req, mdns.RcodeFormatError))
		return
	}
	q := req.Question[0]
	if s.cfg.Internal(q.Name) {
		_ = w.WriteMsg(s.forward(req))
		return
	}
	resp := new(mdns.Msg).SetReply(req)
	resp.Authoritative = true
	if ip4 := s.cfg.ProxyIP.To4(); ip4 != nil && q.Qtype == mdns.TypeA {
		resp.Answer = []mdns.RR{&mdns.A{
			Hdr: mdns.RR_Header{Name: q.Name, Rrtype: mdns.TypeA, Class: mdns.ClassINET, Ttl: 5},
			A:   ip4,
		}}
	}
	_ = w.WriteMsg(resp)
}

func (s *Server) forward(req *mdns.Msg) *mdns.Msg {
	if s.cfg.Upstream == "" {
		return new(mdns.Msg).SetRcode(req, mdns.RcodeNameError)
	}
	c := &mdns.Client{Timeout: 2 * time.Second}
	resp, _, err := c.Exchange(req, s.cfg.Upstream)
	if err != nil {
		return new(mdns.Msg).SetRcode(req, mdns.RcodeServerFailure)
	}
	return resp
}
