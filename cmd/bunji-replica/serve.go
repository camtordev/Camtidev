package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"time"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/replica"
	"github.com/camtordev/bunji/internal/telemetry"
)

// serveOptions are the flags of serve.
type serveOptions struct {
	model, upstream, listen, config, pkg, sessions, oauth string
}

// inputs reads what the package holds: the published model, its blocked routes and the login simulator.
func (o serveOptions) inputs(ctx context.Context) (*model.Model, []model.BlockedRoute, *replica.OAuth, error) {
	dir, err := o.modelDir()
	if err != nil {
		return nil, nil, nil, err
	}
	m, blocked, err := loadPublished(ctx, dir)
	if err != nil {
		return nil, nil, nil, err
	}
	login, err := o.loginSimulator()
	if err != nil {
		return nil, nil, nil, err
	}
	return m, blocked, login, nil
}

// loginSimulator is the login simulator of the package (HU-REP-09): --oauth-upstream and the providers
// of oauth.json; nil without --oauth-upstream.
func (o serveOptions) loginSimulator() (*replica.OAuth, error) {
	if o.oauth == "" {
		return nil, nil
	}
	up, err := url.Parse(o.oauth)
	if err != nil || (up.Scheme != "http" && up.Scheme != "https") || up.Host == "" {
		return nil, fmt.Errorf("invalid --oauth-upstream %q: want an http or https URL", o.oauth)
	}
	if o.pkg == "" {
		return nil, errors.New("--oauth-upstream needs --package, which holds oauth.json")
	}
	providers, err := replica.ReadOAuth(o.pkg)
	if err != nil {
		return nil, err
	}
	return &replica.OAuth{Upstream: up, Providers: providers}, nil
}

// modelDir returns the model folder: --model, or the model folder of --package once its manifest is
// verified, so an altered package does not start (CA-EMP-01.3).
func (o serveOptions) modelDir() (string, error) {
	if o.pkg == "" {
		if o.model == "" {
			return "", errors.New("one of --model or --package is required")
		}
		return o.model, nil
	}
	if _, err := manifest.Verify(o.pkg); err != nil {
		return "", err
	}
	return filepath.Join(o.pkg, "model"), nil
}

// serve wires the replica: configuration, model, state database, agent and HTTP server.
func serve(ctx context.Context, opts serveOptions, tr *i18n.Catalog, e env, logger *slog.Logger) error {
	cfg, err := replica.LoadConfig(opts.config)
	if err != nil {
		return err
	}
	up, err := upstreamURL(opts)
	if err != nil {
		return err
	}
	m, blocked, login, err := opts.inputs(ctx)
	if err != nil {
		return err
	}
	access, err := replica.OpenAccess(ctx, cfg.StateDB, nil)
	if err != nil {
		return err
	}
	defer func() { _ = access.Close() }()
	usage, err := telemetry.OpenSQLiteStore(ctx, cfg.StateDB)
	if err != nil {
		return err
	}
	defer func() { _ = usage.Close() }()
	ag, err := newAgent(cfg, published{m, blocked}, tr, e, usage, logger)
	if err != nil {
		return err
	}
	var password string
	if ba := cfg.Access.BasicAuth; ba != nil {
		password, _ = e.lookup(ba.PasswordEnv)
	}
	deps := replica.Deps{Agent: ag, Access: access, Translator: tr, Logger: logger}
	if opts.sessions != "" {
		if deps.Sessions, err = newSessions(ctx, cfg, opts.sessions, access, e, logger); err != nil {
			return err
		}
		go func() { _ = deps.Sessions.Run(ctx, reapEvery) }()
	}
	srv, err := replica.New(ctx, replica.Options{Upstream: up, Config: cfg, Model: m, Blocked: blocked,
		Password: password, OAuth: login}, deps)
	if err != nil {
		return err
	}
	return listenAndServe(ctx, opts, srv.Handler(), e, logger)
}

// listenAndServe serves h on --listen until ctx ends.
func listenAndServe(ctx context.Context, opts serveOptions, h http.Handler, e env, logger *slog.Logger) error {
	ln, err := net.Listen("tcp", opts.listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", opts.listen, err)
	}
	httpSrv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
	logger.InfoContext(ctx, "replica listening", "addr", ln.Addr().String(), "upstream", opts.upstream,
		"sessions", opts.sessions != "")
	if e.ready != nil {
		e.ready(ln.Addr().String())
	}
	return replica.Serve(ctx, httpSrv, func() error { return httpSrv.Serve(ln) })
}

// upstreamURL is --upstream, or nil with --sessions, where each session has its own application.
func upstreamURL(opts serveOptions) (*url.URL, error) {
	if opts.sessions != "" {
		return nil, nil
	}
	up, err := url.Parse(opts.upstream)
	if err != nil || (up.Scheme != "http" && up.Scheme != "https") || up.Host == "" {
		return nil, fmt.Errorf("invalid --upstream %q: want an http or https URL", opts.upstream)
	}
	return up, nil
}

// loadPublished reads the published model and the routes the review blocked.
func loadPublished(ctx context.Context, dir string) (*model.Model, []model.BlockedRoute, error) {
	store, err := model.NewStore()
	if err != nil {
		return nil, nil, err
	}
	m, err := store.Load(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	blocked, err := model.ReadBlocked(ctx, dir)
	if err != nil {
		return nil, nil, err
	}
	return m, blocked, nil
}

// published is the published model with the routes the review blocked.
type published struct {
	m       *model.Model
	blocked []model.BlockedRoute
}

// newAgent builds the agent over the LLM of the configuration; every call is recorded in usage with
// its session (HU-OBS-01). Without an LLM section or without its API key the replica still works and
// the agent answers that it is not available.
func newAgent(cfg replica.Config, p published, tr *i18n.Catalog, e env, usage telemetry.UsageStore,
	logger *slog.Logger) (agent.Agent, error) {
	unavailable := agent.Unavailable{Translator: tr, Lang: cfg.Language}
	if cfg.LLM == nil {
		logger.Warn("agent unavailable: no llm section in the configuration")
		return unavailable, nil
	}
	rec, err := telemetry.New(telemetry.Options{Store: usage, Prices: cfg.LLM.Prices, Logger: logger})
	if err != nil {
		return nil, err
	}
	gw, err := llm.New(llm.Config{Provider: cfg.LLM.Provider, Model: cfg.LLM.Model, FastModel: cfg.LLM.FastModel,
		BaseURL: cfg.LLM.BaseURL, APIKeyEnv: cfg.LLM.APIKeyEnv},
		llm.Deps{LookupEnv: e.lookup, Logger: logger, Recorder: rec, Provider: e.provider})
	if errors.Is(err, llm.ErrMissingAPIKey) {
		logger.Warn("agent unavailable: missing API key", "variable", cfg.LLM.APIKeyEnv)
		return unavailable, nil
	}
	if err != nil {
		return nil, err
	}
	hidden := make([]string, 0, len(p.blocked))
	for _, b := range p.blocked {
		hidden = append(hidden, b.Title)
	}
	return agent.New(agent.Config{Role: cfg.Role, Lang: cfg.Language},
		agent.Deps{Model: p.m, Gateway: gw, Translator: tr, Logger: logger, Hidden: hidden})
}
