package pack

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/replica"
)

// Files of a deployment folder: deploy.yml of the user, one folder per version, the active version and the logs.
const (
	VersionsDir = "versions"
	CurrentFile = "current"
	LogsDir     = "logs"
)

var (
	// ErrPortBusy reports that the port of the replica is taken; nothing is started (CA-EMP-02.3).
	ErrPortBusy = errors.New("pack: port in use")
	// ErrUnhealthy reports a deployment whose services did not become healthy (CA-EMP-02.3).
	ErrUnhealthy = errors.New("pack: deployment failed")
	// ErrNoVersion reports a rollback to a version that was never deployed in the folder.
	ErrNoVersion = errors.New("pack: version not deployed")
)

// Project is a compose project of a deployment.
type Project struct {
	Name string
	File string
	// Env holds the variables the compose file needs (BUNJI_PORT, BUNJI_DEPLOY_DIR).
	Env []string
}

// ServiceState is the state of one service, as docker compose ps reports it.
type ServiceState struct {
	Service string
	State   string
	Health  string
}

// Runtime is what the deployer needs from Docker.
type Runtime interface {
	Load(ctx context.Context, tar string) error
	// Up starts the project in the background and waits for every service to be running and healthy.
	Up(ctx context.Context, p Project, wait time.Duration) error
	Status(ctx context.Context, p Project) ([]ServiceState, error)
	Logs(ctx context.Context, p Project, service string) ([]byte, error)
	Exec(ctx context.Context, p Project, service string, args ...string) ([]byte, error)
}

// DeployOptions says what to deploy and where.
type DeployOptions struct {
	// Package is the package folder to deploy; empty with Rollback.
	Package string
	// Root is the deployment folder: it keeps deploy.yml and every version.
	Root string
	// Rollback is a version already in Root to go back to (HU-EMP-05).
	Rollback string
	// Wait bounds the health check; zero is two minutes.
	Wait time.Duration
	// PortFree tells whether a host port is free; nil listens on it.
	PortFree func(port int) bool
}

// Deployment is the result of a successful deployment.
type Deployment struct {
	Version string
	Port    int
	// Token is the output of bunji-replica token create: the access link (CA-EMP-02.2).
	Token string
	// Previous is the version that was active before, if any.
	Previous string
}

// Deploy verifies, starts and checks a package (HU-EMP-02), keeping the configuration of the folder across
// versions (HU-EMP-05).
func Deploy(ctx context.Context, opts DeployOptions, rt Runtime) (Deployment, error) {
	root, err := filepath.Abs(opts.Root)
	if err != nil {
		return Deployment{}, fmt.Errorf("pack: deployment folder: %w", err)
	}
	cfg, err := deployConfig(root, opts.Package)
	if err != nil {
		return Deployment{}, err
	}
	version, dir, err := versionDir(root, opts)
	if err != nil {
		return Deployment{}, err
	}
	free := opts.PortFree
	if free == nil {
		free = portFree
	}
	previous := readCurrent(root)
	if previous == "" && !free(cfg.Port) {
		return Deployment{}, recordFailure(root, version,
			fmt.Errorf("%w: %s cannot publish port %d; nothing was started", ErrPortBusy, ReplicaService, cfg.Port))
	}
	p := Project{Name: ProjectNameOf(root), File: filepath.Join(dir, ComposeFile),
		Env: []string{EnvPort + "=" + strconv.Itoa(cfg.Port), EnvDeployDir + "=" + root}}
	p.Env = append(p.Env, EnvProject+"="+p.Name)
	if gid, ok := dockerGID(); ok {
		p.Env = append(p.Env, EnvDockerGID+"="+gid)
	}
	if err := start(ctx, rt, p, dir, opts.Wait); err != nil {
		return Deployment{}, failure(ctx, rt, p, root, version, err)
	}
	if err := writeFile(filepath.Join(root, CurrentFile), []byte(version+"\n")); err != nil {
		return Deployment{}, err
	}
	out, err := rt.Exec(ctx, p, ReplicaService, ReplicaService, "token", "create", "--config",
		DeployMount+"/"+DeployFile)
	if err != nil {
		return Deployment{}, fmt.Errorf("pack: create the access token: %w", err)
	}
	return Deployment{Version: version, Port: cfg.Port, Token: strings.TrimSpace(string(out)), Previous: previous}, nil
}

// deployConfig returns deploy.yml of the folder, copying the default of the package the first time; it is
// validated before anything starts (CA-EMP-04.3).
func deployConfig(root, pkg string) (replica.Config, error) {
	path := filepath.Join(root, DeployFile)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) && pkg != "" {
		if err := copyFile(filepath.Join(pkg, DeployFile), path); err != nil {
			return replica.Config{}, err
		}
	}
	cfg, err := replica.LoadConfig(path)
	if err != nil {
		return replica.Config{}, fmt.Errorf("pack: %w", err)
	}
	return cfg, nil
}

// versionDir verifies the package and copies it to versions/<version>, or finds the version of a rollback.
func versionDir(root string, opts DeployOptions) (string, string, error) {
	if opts.Rollback != "" {
		dir := filepath.Join(root, VersionsDir, filepath.Base(opts.Rollback))
		if _, err := manifest.Verify(dir); err != nil {
			return "", "", fmt.Errorf("%w: %s: %w", ErrNoVersion, opts.Rollback, err)
		}
		return filepath.Base(opts.Rollback), dir, nil
	}
	m, err := manifest.Verify(opts.Package)
	if err != nil {
		return "", "", err
	}
	name, err := freeVersion(root, opts.Package, m.Version)
	if err != nil {
		return "", "", err
	}
	dir := filepath.Join(root, VersionsDir, name)
	if _, err := manifest.Verify(dir); err == nil {
		return name, dir, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return "", "", fmt.Errorf("pack: replace %s: %w", dir, err)
	}
	if err := copyTree(opts.Package, dir); err != nil {
		return "", "", err
	}
	if _, err := manifest.Verify(dir); err != nil {
		return "", "", err
	}
	return name, dir, nil
}

// freeVersion returns the name of a package among the versions of root: its version or, when that one is there with
// another content, its version and a part of its hash. The same commit makes another package after a review, and
// deploying it must not leave the old one running. The old one stays for a rollback.
func freeVersion(root, pkg, version string) (string, error) {
	fresh, err := os.ReadFile(filepath.Join(filepath.Clean(pkg), manifest.FileName))
	if err != nil {
		return "", fmt.Errorf("pack: read manifest: %w", err)
	}
	dir := filepath.Join(root, VersionsDir, version)
	old, err := os.ReadFile(filepath.Join(dir, manifest.FileName))
	if err != nil || bytes.Equal(old, fresh) {
		return version, nil
	}
	if _, err := manifest.Verify(dir); err != nil {
		return version, nil // damaged: replaced
	}
	sum := sha256.Sum256(fresh)
	return version + "-" + hex.EncodeToString(sum[:4]), nil
}

func start(ctx context.Context, rt Runtime, p Project, dir string, wait time.Duration) error {
	for _, tar := range []string{ImagesFile, ReplicaImagesFile} {
		if err := rt.Load(ctx, filepath.Join(dir, tar)); err != nil {
			return fmt.Errorf("pack: load %s: %w", tar, err)
		}
	}
	if wait <= 0 {
		wait = 2 * time.Minute
	}
	return rt.Up(ctx, p, wait)
}

// failure names the services that are not healthy, keeps the logs of every service and returns the error.
func failure(ctx context.Context, rt Runtime, p Project, root, version string, cause error) error {
	states, _ := rt.Status(ctx, p)
	var bad []string
	for _, s := range states {
		if s.State != "running" || s.Health == "unhealthy" || s.Health == "starting" {
			bad = append(bad, s.Service+" ("+strings.TrimSpace(s.State+" "+s.Health)+")")
		}
		if logs, err := rt.Logs(ctx, p, s.Service); err == nil {
			_ = writeFile(filepath.Join(root, LogsDir, version, s.Service+".log"), logs)
		}
	}
	if len(bad) == 0 {
		bad = []string{"compose"}
	}
	return recordFailure(root, version, fmt.Errorf("%w: %s: %w", ErrUnhealthy, strings.Join(bad, ", "), cause))
}

// recordFailure keeps the error next to the logs, so it is still there after the terminal closes.
func recordFailure(root, version string, err error) error {
	path := filepath.Join(root, LogsDir, version, "deploy.log")
	line := time.Now().UTC().Format(time.RFC3339) + " " + err.Error() + "\n"
	if werr := writeFile(path, []byte(line)); werr != nil {
		return errors.Join(err, werr)
	}
	return fmt.Errorf("%w (logs in %s)", err, filepath.Dir(path))
}

func readCurrent(root string) string {
	data, err := os.ReadFile(filepath.Join(root, CurrentFile))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// ProjectNameOf is the compose project of a deployment folder; it is stable, so a new version replaces the
// containers of the previous one.
func ProjectNameOf(root string) string {
	sum := sha256.Sum256([]byte(root))
	return "bunji-" + hex.EncodeToString(sum[:])[:10]
}

func portFree(port int) bool {
	l, err := net.Listen("tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}
