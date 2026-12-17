package replica

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"golang.org/x/time/rate"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/model"
)

// PathPrefix is the prefix of every path served by the replica itself; the rest goes to the app.
const PathPrefix = "/__bunji/"

// Paths served by the replica.
const (
	WidgetJSPath  = PathPrefix + "widget.js"
	WidgetCSSPath = PathPrefix + "widget.css"
	AskPath       = PathPrefix + "api/ask"
	// StatePath receives where the client is while it follows a guide (HU-AGE-02).
	StatePath = PathPrefix + "api/state"
)

// ErrInvalidOptions reports missing options or dependencies of New.
var ErrInvalidOptions = errors.New("replica: invalid options")

// Translator gives the texts of the replica; *i18n.Catalog satisfies it.
type Translator interface {
	// T returns the message for key in lang, formatted with args.
	T(lang, key string, args ...any) string
}

// Options configure a Server.
type Options struct {
	// Upstream is the base URL of the running application, shared by every client; nil when Deps.Sessions
	// gives each client its own application.
	Upstream *url.URL
	// Config is the deployment configuration.
	Config Config
	// Model is the published model: screens with dev messages and integrations (HU-REP-07).
	Model *model.Model
	// Blocked are the routes of the screens hidden by the review, read from blocked.json of the published
	// model; a GET to one of them gets the "not available" page (CA-REV-01.3).
	Blocked []model.BlockedRoute
	// Password is the basic authentication password, read by the caller from Config.Access.BasicAuth.PasswordEnv.
	Password string
	// OAuth is the login simulator of the package; nil when the system uses no external login (HU-REP-09).
	OAuth *OAuth
}

// Deps are the collaborators of a Server.
type Deps struct {
	// Agent answers the questions of the widget. Required.
	Agent agent.Agent
	// Access keeps tokens and sessions. Required.
	Access *Access
	// Translator gives the texts. Required.
	Translator Translator
	// Clock measures the rate limit; nil uses the system clock.
	Clock Clock
	// Logger is the injected logger; nil discards.
	Logger *slog.Logger
	// Sessions gives each client its own container and database (HU-REP-01); nil serves Options.Upstream.
	Sessions *Manager
	// OnReset is called with the session ID after a reset, such as to forget the conversation (HU-AGE-09).
	OnReset func(id string)
}

// Server is the replica server.
type Server struct {
	opts    Options
	deps    Deps
	guard   *guard
	proxy   *httputil.ReverseProxy
	handler http.Handler
}

// New builds the server. The basic authentication is enabled only with a password.
func New(ctx context.Context, opts Options, deps Deps) (*Server, error) {
	if (opts.Upstream == nil) == (deps.Sessions == nil) || opts.Model == nil || deps.Agent == nil ||
		deps.Access == nil || deps.Translator == nil {
		return nil, fmt.Errorf("%w: upstream or sessions, model, agent, access and translator are required",
			ErrInvalidOptions)
	}
	if opts.Config.Access.BasicAuth != nil && opts.Password == "" {
		return nil, fmt.Errorf("%w: basic authentication without password (set %s)", ErrInvalidOptions,
			opts.Config.Access.BasicAuth.PasswordEnv)
	}
	opts.Config = opts.Config.withDefaults()
	if deps.Clock == nil {
		deps.Clock = SystemClock{}
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.DiscardHandler)
	}
	key, err := deps.Access.CookieKey(ctx)
	if err != nil {
		return nil, err
	}
	s := &Server{opts: opts, deps: deps}
	if f, ok := deps.Agent.(interface{ Forget(session string) }); ok && deps.Sessions != nil {
		deps.Sessions.OnClose = f.Forget
	}
	pg := pages{tr: deps.Translator, lang: opts.Config.Language}
	s.guard = &guard{access: deps.Access, key: key, cfg: opts.Config.Access, password: opts.Password,
		clock: deps.Clock, pages: pg, limiters: map[string]*rate.Limiter{}}
	s.proxy = s.newProxy(pg)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+WidgetJSPath, s.serveAsset("widget.js", "text/javascript; charset=utf-8"))
	mux.HandleFunc("GET "+WidgetCSSPath, s.serveAsset("widget.css", "text/css; charset=utf-8"))
	mux.HandleFunc("POST "+AskPath, s.ask)
	mux.HandleFunc("POST "+StatePath, s.track)
	s.sessionRoutes(mux, pg)
	if opts.OAuth != nil && opts.OAuth.Upstream != nil {
		mux.Handle(OAuthPath, s.oauth(pg))
	}
	mux.HandleFunc(PathPrefix, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.Handle("/", s.blockHidden(pg, s.toSession(pg, s.proxy)))
	s.handler = withHealth(underBase(opts.Config.BasePath(), s.guard.wrap(mux)))
	return s, nil
}

// HealthPath answers 200 without a token, for the healthcheck of the deployment (HU-EMP-02).
const HealthPath = PathPrefix + "health"

func withHealth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == HealthPath {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			_, _ = w.Write([]byte("ok\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// blockHidden answers 404 with the "not available" page for a GET of a blocked route and passes the rest.
func (s *Server) blockHidden(pg pages, next http.Handler) http.Handler {
	blocked := &model.Model{}
	for _, b := range s.opts.Blocked {
		blocked.Screens = append(blocked.Screens, model.Screen{Route: b.Route, Method: b.Method})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if _, hit := agent.MatchScreen(blocked, r.URL.Path); hit {
				pg.error(w, r, http.StatusNotFound, "replica.screen.unavailable")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Handler returns the HTTP handler of the replica.
func (s *Server) Handler() http.Handler { return s.handler }

// Serve serves the replica on srv until ctx is done, then shuts it down gracefully.
func Serve(ctx context.Context, srv *http.Server, listen func() error) error {
	errc := make(chan error, 1)
	go func() { errc <- listen() }()
	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("replica: serve: %w", err)
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			return fmt.Errorf("replica: shutdown: %w", err)
		}
		return nil
	}
}
