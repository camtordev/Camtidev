package replica

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/dbclone"
)

// SessionFile is the file of the package that describes the sessions.
const SessionFile = "session.json"

// Default limits of a session container.
const (
	DefaultSessionMemory = 512 << 20
	DefaultSessionCPUs   = 1.0
	DefaultSessionPids   = 512
)

// SessionSpec says how to make the container and the database of each session: the web service of the
// system with its environment, the database to clone and the roles that log in (session.json).
type SessionSpec struct {
	Image      string            `json:"image"`
	Env        map[string]string `json:"env,omitempty"`
	Entrypoint []string          `json:"entrypoint,omitempty"`
	Cmd        []string          `json:"cmd,omitempty"`
	WorkingDir string            `json:"working_dir,omitempty"`
	User       string            `json:"user,omitempty"`
	// DNS are the resolvers of the container: the simulators of the deployment. Empty means the ones of Docker.
	DNS []string `json:"dns,omitempty"`
	// Port is the port the application listens on inside its container.
	Port int `json:"port"`
	// Database is the database to clone per session; nil when the system has none.
	Database *SessionDB `json:"database,omitempty"`
	// Mongo is the MongoDB to clone per session; nil when the system has none or its sessions share it.
	Mongo *SessionMongo `json:"mongo,omitempty"`
	// Roles are the roles with their test users; DefaultRole is the one a new session starts with.
	Roles       []RoleLogin `json:"roles,omitempty"`
	DefaultRole string      `json:"default_role,omitempty"`
	LoginPath   string      `json:"login_path,omitempty"`
	// Capabilities the container keeps after dropping all; empty means DefaultCapabilities.
	Capabilities []string `json:"capabilities,omitempty"`
	// Memory (bytes), CPUs and Pids limit each container; 0 means the defaults.
	Memory int64   `json:"memory,omitempty"`
	CPUs   float64 `json:"cpus,omitempty"`
	Pids   int64   `json:"pids,omitempty"`
}

// SessionDB is the database service of the deployment and its credentials, which are those of the
// sandbox and never real ones.
type SessionDB struct {
	Service  string `json:"service"`
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	Port     int    `json:"port"`
	// DumpCommand is mysqldump or mariadb-dump for MySQL and MariaDB.
	DumpCommand string `json:"dump_command,omitempty"`
}

// ReadSessionSpec reads session.json.
func ReadSessionSpec(path string) (SessionSpec, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return SessionSpec{}, fmt.Errorf("replica: read sessions: %w", err)
	}
	var s SessionSpec
	if err := json.Unmarshal(b, &s); err != nil {
		return SessionSpec{}, fmt.Errorf("replica: read sessions: %w", err)
	}
	if s.Image == "" || s.Port <= 0 {
		return SessionSpec{}, fmt.Errorf("%w: %s needs an image and a port", ErrInvalidOptions, path)
	}
	return s, nil
}

// DockerBackend makes each session as a hardened container of the application on the internal network,
// with its own clone of the database (HU-REP-01, HU-REP-02, HU-REP-11).
type DockerBackend struct {
	Docker *Docker
	Spec   SessionSpec
	// Network is the internal network of the system that the session containers join.
	Network string
	// Cloner clones the database; nil when the system has none.
	Cloner dbclone.Cloner
	// Runtime is "runsc" with gVisor, empty for the default runtime.
	Runtime string
	// Address returns the host name the replica reaches a container at; nil uses the container name.
	Address func(ctx context.Context, key string) (string, error)
	// Ready bounds the wait for the application of a new session; 0 means 3 minutes.
	Ready time.Duration
	// Client checks that the application answers; nil uses a client with a short timeout.
	Client *http.Client
}

// cloneName is the database of a session, a valid identifier for dbclone.
func cloneName(key string) string {
	return "s_" + strings.TrimPrefix(key, SessionPrefix)
}

// Prepare implements Backend.
func (b *DockerBackend) Prepare(ctx context.Context, key string) (string, error) {
	env := b.Spec.Env
	if b.Cloner != nil && b.Spec.Database != nil {
		target, err := b.Cloner.Clone(ctx, cloneName(key))
		if err != nil {
			return "", err
		}
		env = sessionEnv(env, b.Spec.Database.Name, target.Database)
	}
	if b.Spec.Mongo != nil {
		address, err := b.cloneMongo(ctx, cloneName(key))
		if err != nil {
			return "", err
		}
		env = mongoSessionEnv(env, *b.Spec.Mongo, address)
	}
	// The guard only lets the replica act on session containers by their name, not by their ID.
	if _, err := b.Docker.Create(ctx, key, b.containerSpec(key, env)); err != nil {
		return "", err
	}
	if err := b.Docker.Start(ctx, key); err != nil {
		return "", err
	}
	host := key
	if b.Address != nil {
		var err error
		if host, err = b.Address(ctx, key); err != nil {
			return "", err
		}
	}
	upstream := "http://" + host + ":" + strconv.Itoa(b.Spec.Port)
	return upstream, b.waitReady(ctx, upstream)
}

// containerSpec is the hardened create request of a session container (CA-REP-11.2).
func (b *DockerBackend) containerSpec(key string, env map[string]string) ContainerSpec {
	caps := b.Spec.Capabilities
	if len(caps) == 0 {
		caps = DefaultCapabilities
	}
	mem, cpus, pids := b.Spec.Memory, b.Spec.CPUs, b.Spec.Pids
	if mem <= 0 {
		mem = DefaultSessionMemory
	}
	if cpus <= 0 {
		cpus = DefaultSessionCPUs
	}
	if pids <= 0 {
		pids = DefaultSessionPids
	}
	vars := make([]string, 0, len(env))
	for k, v := range env {
		vars = append(vars, k+"="+v)
	}
	return ContainerSpec{Image: b.Spec.Image, Env: vars, Entrypoint: b.Spec.Entrypoint, Cmd: b.Spec.Cmd,
		WorkingDir: b.Spec.WorkingDir, User: b.Spec.User, Labels: map[string]string{"bunji.session": key},
		HostConfig: HostConfig{CapDrop: []string{"ALL"}, CapAdd: caps, SecurityOpt: []string{"no-new-privileges"},
			NetworkMode: b.Network, Memory: mem, NanoCPUs: int64(cpus * 1e9), PidsLimit: &pids,
			Runtime: b.Runtime, DNS: b.Spec.DNS},
		Networking: &NetworkingConfig{EndpointsConfig: map[string]EndpointSettings{b.Network: {}}}}
}

// waitReady waits until the application of a session answers HTTP without a server error.
func (b *DockerBackend) waitReady(ctx context.Context, upstream string) error {
	wait := b.Ready
	if wait <= 0 {
		wait = 3 * time.Minute
	}
	client := b.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream+"/", nil)
		if err != nil {
			return fmt.Errorf("replica: session: %w", err)
		}
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("replica: session application did not answer within %s", wait)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Destroy implements Backend: it removes the container and drops the database clone (CA-REP-06.3).
func (b *DockerBackend) Destroy(ctx context.Context, key string) error {
	var errs []error
	if err := b.Docker.Remove(ctx, key); err != nil && !strings.Contains(err.Error(), "404") {
		errs = append(errs, err)
	}
	if b.Cloner != nil && b.Spec.Database != nil {
		if err := b.Cloner.Drop(ctx, cloneName(key)); err != nil {
			errs = append(errs, err)
		}
	}
	if b.Spec.Mongo != nil {
		if err := b.dropMongo(ctx, cloneName(key)); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// dbURLPath matches the database name at the end of the path of a connection URL.
var dbURLPath = regexp.MustCompile(`^([a-z][a-z0-9+.:-]*://[^?#]*/)([^/?#]+)([?#].*)?$`)

// sessionEnv points the connection variables of the application to the clone: a variable whose value is
// the template database (DB_DATABASE) and the connection URLs that end in it (DATABASE_URL,
// SPRING_DATASOURCE_URL).
func sessionEnv(env map[string]string, template, clone string) map[string]string {
	out := make(map[string]string, len(env))
	for k, v := range env {
		switch m := dbURLPath.FindStringSubmatch(v); {
		case v == template && strings.Contains(strings.ToUpper(k), "DB") ||
			v == template && strings.Contains(strings.ToUpper(k), "DATABASE"):
			v = clone
		case m != nil && m[2] == template:
			v = m[1] + clone + m[3]
		}
		out[k] = v
	}
	return out
}

// DockerRunner runs the commands of dbclone in the database container through the restricted Docker API.
type DockerRunner struct {
	Docker *Docker
	// Container is the name of the database container.
	Container string
}

// Run implements dbclone.Runner.
func (r DockerRunner) Run(ctx context.Context, command ...string) (string, error) {
	return r.Docker.Exec(ctx, r.Container, command...)
}

// FindService returns the name of the running container of a compose service of project.
func FindService(ctx context.Context, d *Docker, project, service string) (string, error) {
	list, err := d.List(ctx, "com.docker.compose.project="+project, "com.docker.compose.service="+service)
	if err != nil {
		return "", err
	}
	for _, c := range list {
		if c.Running {
			return c.Name, nil
		}
	}
	return "", fmt.Errorf("%w: no running container of service %s in %s", ErrDocker, service, project)
}

// CheckGVisor fails when gVisor is configured but the Docker server has no runsc runtime (CA-REP-11.3).
func CheckGVisor(ctx context.Context, d *Docker) error {
	runtimes, err := d.Runtimes(ctx)
	if err != nil {
		return err
	}
	for _, r := range runtimes {
		if r == "runsc" {
			return nil
		}
	}
	return fmt.Errorf("%w: gvisor is true in deploy.yml but the Docker server has no runsc runtime "+
		"(available: %s); install gVisor or set gvisor: false", ErrInvalidConfig, strings.Join(runtimes, ", "))
}
