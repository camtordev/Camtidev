package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/dbclone"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/replica"
)

// Environment of a deployment with sessions, set by its compose file.
const (
	envDockerHost     = "DOCKER_HOST"
	envProject        = "BUNJI_PROJECT"
	envSessionNetwork = "BUNJI_SESSION_NETWORK"
)

// reapEvery is how often the idle and revoked sessions are closed.
const reapEvery = 15 * time.Second

// newSessions wires the sessions of a deployment: the restricted Docker API, gVisor if configured, the
// template of the database and the manager (HU-REP-01 to HU-REP-06, HU-REP-11).
func newSessions(ctx context.Context, cfg replica.Config, path string, access *replica.Access, e env,
	logger *slog.Logger) (*replica.Manager, error) {
	spec, err := replica.ReadSessionSpec(path)
	if err != nil {
		return nil, err
	}
	host, _ := e.lookup(envDockerHost)
	network, _ := e.lookup(envSessionNetwork)
	project, _ := e.lookup(envProject)
	if host == "" || network == "" || project == "" {
		return nil, fmt.Errorf("sessions need %s, %s and %s", envDockerHost, envSessionNetwork, envProject)
	}
	docker, err := replica.NewDocker(host)
	if err != nil {
		return nil, err
	}
	backend := &replica.DockerBackend{Docker: docker, Spec: spec, Network: network}
	if cfg.GVisor {
		if err := replica.CheckGVisor(ctx, docker); err != nil {
			return nil, err
		}
		backend.Runtime = "runsc"
	}
	if backend.Cloner, err = templateCloner(ctx, docker, spec, project, logger); err != nil {
		return nil, err
	}
	if removed, err := backend.Sweep(ctx); err != nil {
		logger.WarnContext(ctx, "sessions of an earlier process not removed", "error", err)
	} else if removed > 0 {
		logger.InfoContext(ctx, "sessions of an earlier process removed", "sessions", removed)
	}
	idle, err := idleTimeout(cfg.IdleTimeout)
	if err != nil {
		return nil, err
	}
	return replica.NewManager(replica.ManagerConfig{MaxSessions: cfg.MaxSessions, IdleTimeout: idle,
		Roles: spec.Roles, DefaultRole: spec.DefaultRole}, backend,
		replica.FormLogin{LoginPath: spec.LoginPath}, access, nil, logger)
}

// templateCloner finds the database of the deployment and freezes its data as the template of the clones.
func templateCloner(ctx context.Context, docker *replica.Docker, spec replica.SessionSpec,
	project string, logger *slog.Logger) (dbclone.Cloner, error) {
	db := spec.Database
	if db == nil {
		return nil, nil
	}
	container, err := replica.FindService(ctx, docker, project, db.Service)
	if err != nil {
		return nil, fmt.Errorf("database service %s: %w", db.Service, err)
	}
	runner := replica.DockerRunner{Docker: docker, Container: container}
	cloner, err := dbclone.New(dbclone.Config{Engine: db.Engine, Runner: runner, Clock: replica.SystemClock{},
		Database: db.Name, User: db.User,
		Password: db.Password, Host: db.Service, Port: db.Port, Dir: "/tmp", DumpCommand: db.DumpCommand})
	if err != nil {
		return nil, err
	}
	// The database may still be starting: its template is made once it answers.
	var last error
	for range 60 {
		// The image loads the data template with a server that only listens on its socket; the template
		// is made once the server answers on TCP, after that load.
		if _, last = runner.Run(ctx, readyProbe(db)...); last == nil {
			last = cloner.MakeTemplate(ctx)
		}
		if last == nil {
			logger.InfoContext(ctx, "database template ready", "container", container)
			return cloner, nil
		}
		logger.WarnContext(ctx, "database template not ready", "container", container, "error", last)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("template of the database: %w", last)
}

// readyProbe answers only when the database listens on TCP, that is, once its image finished loading
// the data.
func readyProbe(db *replica.SessionDB) []string {
	port := strconv.Itoa(db.Port)
	if db.Engine == dbclone.EnginePostgres {
		return []string{"pg_isready", "-h", "127.0.0.1", "-p", port, "-U", db.User, "-d", db.Name}
	}
	return []string{"mysqladmin", "ping", "--protocol=tcp", "-h", "127.0.0.1", "-P", port, "-u" + db.User,
		"-p" + db.Password}
}

// idleTimeout reads idle_timeout; empty means 10 minutes (HU-REP-06).
func idleTimeout(s string) (time.Duration, error) {
	if s == "" {
		return 10 * time.Minute, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%w: idle_timeout %q", replica.ErrInvalidConfig, s)
	}
	return d, nil
}

// guardOptions are the flags of docker-guard.
type guardOptions struct {
	sessions, project, upstream, listen, config string
}

func guardCommand(tr *i18n.Catalog, e env, logger *slog.Logger) *cobra.Command {
	var opts guardOptions
	cmd := &cobra.Command{
		Use:   "docker-guard",
		Short: tr.T(defaultLang, "replica.cmd.guard.short"),
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runGuard(cmd.Context(), opts, e, logger)
		},
	}
	cmd.Flags().StringVar(&opts.sessions, "sessions", "", "session recipe (session.json of the package)")
	cmd.Flags().StringVar(&opts.project, "project", "", "compose project of the deployment")
	cmd.Flags().StringVar(&opts.upstream, "upstream", "", "URL of the restricted socket proxy")
	cmd.Flags().StringVar(&opts.listen, "listen", "0.0.0.0:2375", "address to listen on")
	cmd.Flags().StringVar(&opts.config, "config", "",
		"deployment configuration (deploy.yml); with gvisor: true session containers must use runsc")
	for _, f := range []string{"sessions", "project", "upstream"} {
		_ = cmd.MarkFlagRequired(f)
	}
	return cmd
}

// runGuard serves the Docker guard: only the calls of the replica and only hardened session containers
// of the images of the package reach the socket proxy (CA-REP-11.1, 11.2).
func runGuard(ctx context.Context, opts guardOptions, e env, logger *slog.Logger) error {
	spec, err := replica.ReadSessionSpec(opts.sessions)
	if err != nil {
		return err
	}
	up, err := url.Parse(opts.upstream)
	if err != nil || up.Host == "" {
		return fmt.Errorf("invalid --upstream %q", opts.upstream)
	}
	prefix := opts.project + "-"
	if spec.Database != nil {
		prefix += spec.Database.Service + "-"
	}
	cfg := replica.GuardConfig{Upstream: up, Images: []string{spec.Image}, Capabilities: spec.Capabilities,
		DNS: spec.DNS, ExecPrefix: prefix}
	if network, ok := e.lookup(envSessionNetwork); ok {
		cfg.Network = network
	}
	if opts.config != "" {
		dc, err := replica.LoadConfig(opts.config)
		if err != nil {
			return err
		}
		if dc.GVisor {
			cfg.Runtime = "runsc"
		}
	}
	guard, err := replica.NewDockerGuard(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", opts.listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", opts.listen, err)
	}
	srv := &http.Server{Handler: guard, ReadHeaderTimeout: 10 * time.Second}
	logger.InfoContext(ctx, "docker guard listening",
		"addr", ln.Addr().String(), "images", strings.Join(cfg.Images, ","))
	if e.ready != nil {
		e.ready(ln.Addr().String())
	}
	err = replica.Serve(ctx, srv, func() error { return srv.Serve(ln) })
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}
