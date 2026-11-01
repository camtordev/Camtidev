// Package sandbox starts a recipe with Docker Compose and checks that it is healthy.
//
// Throwaway P1 code. Isolation (internal network, egress proxy) is out of P1 scope.
package sandbox

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/camtidev/spikes/p1/internal/recipe"
)

// Runner drives one compose project.
type Runner struct {
	Project string // compose project name, e.g. camtidev-p1-<key>
	WorkDir string // where the generated compose file and logs go
	SrcDir  string // materialized project
	// SeedProxy and SeedCA are the opt-in host workaround for TLS-inspecting proxies, applied only to
	// seed steps so they can reach package registries. Empty means off.
	SeedProxy string
	SeedCA    string
}

// ErrUnhealthy means the health check did not get a non-5xx answer in time.
var ErrUnhealthy = errors.New("health check failed")

type composeFile struct {
	Name     string                    `yaml:"name"`
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string            `yaml:"image,omitempty"`
	Command     any               `yaml:"command,omitempty"`
	Environment map[string]string `yaml:"environment,omitempty"`
	Ports       []string          `yaml:"ports,omitempty"`
	Volumes     []string          `yaml:"volumes,omitempty"`
	Profiles    []string          `yaml:"profiles,omitempty"`
	DependsOn   []string          `yaml:"depends_on,omitempty"`
}

// ComposeFor renders the compose file for a recipe built with Railpack or images.
func (r Runner) ComposeFor(rc recipe.Recipe) ([]byte, error) {
	cf := composeFile{Name: r.Project, Services: map[string]composeService{}}
	var deps []string
	for _, s := range rc.Services {
		svc := composeService{Image: s.Image, Environment: s.Env}
		if len(s.Command) > 0 {
			svc.Command = s.Command
		}
		if s.Port != 0 {
			svc.Ports = []string{fmt.Sprintf("127.0.0.1::%d", s.Port)}
		}
		cf.Services[s.Name] = svc
		deps = append(deps, s.Name)
	}
	sort.Strings(deps)
	for _, c := range rc.Components {
		svc := composeService{Image: c.Image, Environment: c.Env, DependsOn: deps,
			Ports: []string{fmt.Sprintf("127.0.0.1::%d", c.Port)}}
		if c.Command != "" {
			svc.Command = c.Command
		}
		cf.Services[c.Name] = svc
	}
	for _, st := range rc.Seed {
		svc := composeService{Image: st.Image, Command: st.Command, Profiles: []string{"seed"}}
		if st.MountSource {
			svc.Volumes = []string{r.SrcDir + ":/src:ro"}
		}
		r.applySeedWorkaround(&svc)
		cf.Services["seed-"+st.Name] = svc
	}
	return yaml.Marshal(cf)
}

func (r Runner) applySeedWorkaround(svc *composeService) {
	if r.SeedProxy == "" && r.SeedCA == "" {
		return
	}
	svc.Environment = map[string]string{}
	if r.SeedProxy != "" {
		svc.Environment["HTTPS_PROXY"] = r.SeedProxy
		svc.Environment["NO_PROXY"] = "localhost,127.0.0.1"
	}
	if r.SeedCA != "" {
		const ca = "/etc/ssl/certs/ca-certificates.crt"
		svc.Volumes = append(svc.Volumes, r.SeedCA+":"+ca+":ro")
		for _, k := range []string{"SSL_CERT_FILE", "PIP_CERT", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS"} {
			svc.Environment[k] = ca
		}
	}
}

// composeArgs returns the base arguments for every compose call of this recipe.
func (r Runner) composeArgs(rc recipe.Recipe) ([]string, error) {
	if rc.Method == recipe.MethodCompose {
		return []string{"compose", "-p", r.Project, "-f", filepath.Join(r.SrcDir, rc.ComposeFile)}, nil
	}
	data, err := r.ComposeFor(rc)
	if err != nil {
		return nil, fmt.Errorf("render compose: %w", err)
	}
	path := filepath.Join(r.WorkDir, "compose.generated.yml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return nil, fmt.Errorf("write compose: %w", err)
	}
	return []string{"compose", "-p", r.Project, "-f", path}, nil
}

// Up starts services and components, runs seed steps and waits for health.
func (r Runner) Up(ctx context.Context, rc recipe.Recipe) (string, error) {
	base, err := r.composeArgs(rc)
	if err != nil {
		return "", err
	}
	if out, err := docker(ctx, append(base, "up", "-d", "--build", "--wait", "--wait-timeout", "120")...); err != nil {
		return out, fmt.Errorf("compose up: %w", err)
	}
	if err := r.waitServices(ctx, base, rc); err != nil {
		return "", err
	}
	for _, st := range rc.Seed {
		args := append(base, "--profile", "seed", "run", "--rm", "seed-"+st.Name)
		if out, err := docker(ctx, args...); err != nil {
			return out, fmt.Errorf("seed step %s: %w", st.Name, err)
		}
	}
	url, err := r.endpoint(ctx, base, rc.Health.Component, healthPort(rc))
	if err != nil {
		return "", err
	}
	return url + rc.Health.Path, r.waitHealthy(ctx, url+rc.Health.Path, time.Duration(rc.Health.TimeoutSec)*time.Second)
}

func (r Runner) waitServices(ctx context.Context, base []string, rc recipe.Recipe) error {
	for _, s := range rc.Services {
		if s.Ready == "" {
			continue
		}
		url, err := r.endpoint(ctx, base, s.Name, s.Port)
		if err != nil {
			return err
		}
		if err := r.waitHealthy(ctx, url+s.Ready, 90*time.Second); err != nil {
			return fmt.Errorf("service %s not ready: %w", s.Name, err)
		}
	}
	return nil
}

func healthPort(rc recipe.Recipe) int {
	for _, c := range rc.Components {
		if c.Name == rc.Health.Component {
			return c.Port
		}
	}
	return 0
}

func (r Runner) endpoint(ctx context.Context, base []string, service string, port int) (string, error) {
	out, err := docker(ctx, append(base, "port", service, fmt.Sprint(port))...)
	if err != nil {
		return "", fmt.Errorf("published port of %s: %w: %s", service, err, out)
	}
	return "http://" + strings.TrimSpace(strings.Split(out, "\n")[0]), nil
}

// waitHealthy polls url until it answers below 500 or the timeout ends.
func (r Runner) waitHealthy(ctx context.Context, url string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	client := &http.Client{Timeout: 5 * time.Second}
	last := "no answer"
	for time.Now().Before(deadline) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := client.Do(req)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode < 500 {
				return nil
			}
			last = resp.Status
		} else {
			last = err.Error()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return fmt.Errorf("%w: %s: %s", ErrUnhealthy, url, last)
}

// Logs saves the logs of every container of the project and returns them.
func (r Runner) Logs(ctx context.Context, rc recipe.Recipe) string {
	base, err := r.composeArgs(rc)
	if err != nil {
		return err.Error()
	}
	out, _ := docker(ctx, append(base, "logs", "--no-color", "--tail", "200")...)
	_ = os.WriteFile(filepath.Join(r.WorkDir, "containers.log"), []byte(out), 0o644)
	return out
}

// Down removes containers, networks and volumes of the project.
func (r Runner) Down(ctx context.Context, rc recipe.Recipe) error {
	base, err := r.composeArgs(rc)
	if err != nil {
		return err
	}
	if out, err := docker(ctx, append(base, "--profile", "seed", "down", "-v", "--remove-orphans")...); err != nil {
		return fmt.Errorf("compose down: %w: %s", err, out)
	}
	return nil
}

func docker(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}
