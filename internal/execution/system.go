package execution

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// System is a running system with its addresses. It is saved as system.json.
type System struct {
	// Project is the compose project name.
	Project string `json:"project"`
	// URL is the base URL of the web interface on the host.
	URL string `json:"url"`
	// HealthURL is the URL that answered the health check.
	HealthURL string `json:"healthUrl"`
	// Web is the component or compose service that serves the web interface.
	Web string `json:"web"`
	// App is the component that runs the commands of the application, such as its seeders, when it is not Web: behind a
	// gateway, the backend.
	App string `json:"app,omitempty"`
	// Folder is the folder of the project that the container of WebComponent has as its root; empty for the whole
	// project.
	Folder string `json:"folder,omitempty"`
	// Framework is the framework of the component that runs the commands, if known.
	Framework string `json:"framework,omitempty"`
	// Network is the Docker network the browser joins to reach the web service; empty means the default network of
	// the compose project. An isolated sandbox has its own (HU-EJE-09).
	Network string `json:"network,omitempty"`
	// SimulatorsIP is the address of the simulators on that network, or "" without them.
	SimulatorsIP string `json:"simulatorsIp,omitempty"`
	// Compose describes the compose files of the system.
	Compose sandbox.Compose `json:"compose"`
	// GeneratedEnv lists, per component, the variables that got a new random value.
	GeneratedEnv map[string][]string `json:"generatedEnv,omitempty"`

	cmd sandbox.Commander
	// stopScheduler ends the scheduler of the system; nil when it has none.
	stopScheduler context.CancelFunc
}

// onlyBackend returns the component beside a frontend without a route to it: a browser that calls the backend
// by its whole address shows none, and the commands of the application still belong to the backend.
func onlyBackend(rc recipe.Recipe, frontend string) string {
	backend := ""
	for _, c := range rc.Components {
		if c.Name == frontend {
			continue
		}
		if backend != "" {
			return ""
		}
		backend = c.Name
	}
	return backend
}

func newSystem(t sandbox.Target, rc recipe.Recipe, run *sandbox.Running, cmd sandbox.Commander,
	isolated bool) *System {
	sys := &System{cmd: cmd, Project: t.Project, URL: run.URL, HealthURL: run.URL + rc.Health.Path, Web: rc.WebName(),
		Compose: *run.Compose, SimulatorsIP: run.SimulatorsIP, GeneratedEnv: map[string][]string{}}
	if rc.Gateway != nil && sys.Web == recipe.GatewayName {
		sys.App = rc.Gateway.Default
		if len(rc.Gateway.Routes) > 0 {
			sys.App = rc.Gateway.Routes[0].Component
		} else if backend := onlyBackend(rc, rc.Gateway.Default); backend != "" {
			sys.App = backend
		}
	}
	if c, ok := rc.Component(sys.Web); ok && cascade.FrontendFramework(c.Framework) {
		sys.App = onlyBackend(rc, c.Name)
	}
	if c, ok := rc.Component(sys.WebComponent()); ok {
		sys.Framework = c.Framework
		if folder := path.Clean(c.Path); folder != "." {
			sys.Folder = folder
		}
	} else if rc.Compose != nil {
		sys.Framework = rc.Compose.Framework
	}
	if isolated {
		sys.Network = t.Project + "_" + sandbox.NetworkSandbox
	}
	for name, env := range run.Env {
		sys.GeneratedEnv[name] = env.Generated
	}
	return sys
}

// LoadSystem reads system.json, for a later stage that runs commands in the system.
func LoadSystem(path string, cmd sandbox.Commander) (*System, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("execution: read system: %w", err)
	}
	var sys System
	if err := json.Unmarshal(data, &sys); err != nil {
		return nil, fmt.Errorf("execution: decode system: %w", err)
	}
	sys.cmd = cmd
	return &sys, nil
}

func (s *System) compose(fallback sandbox.Commander) *sandbox.Compose {
	cmd := s.cmd
	if cmd == nil {
		cmd = fallback
	}
	if cmd == nil {
		cmd = sandbox.ExecCommander{}
	}
	return s.Compose.WithCommander(cmd)
}

// Exec runs command in the container of component with the extra variables env and returns its
// output.
func (s *System) Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error) {
	out, err := s.compose(nil).Exec(ctx, component, env, command...)
	if err != nil {
		return out, fmt.Errorf("execution: exec in %s: %w", component, err)
	}
	return out, nil
}

// Read runs a command that only reads the code of component, and returns its output. To list its routes an application
// is loaded a second time next to the one that runs: when both do not fit in the memory of the container, the command
// runs in a container of its own, with the same limit (WorkHub-AI).
func (s *System) Read(ctx context.Context, component string, env map[string]string, command ...string) (string, error) {
	out, err := s.Exec(ctx, component, env, command...)
	if !sandbox.Killed(err) || len(env) > 0 {
		return out, err
	}
	if out, err = s.compose(nil).Alone(ctx, component, command...); err != nil {
		return out, fmt.Errorf("execution: run apart from %s: %w", component, err)
	}
	return out, nil
}

// Logs returns what the container of component has written.
func (s *System) Logs(ctx context.Context, component string) (string, error) {
	out, err := s.compose(nil).Logs(ctx, component)
	if err != nil {
		return out, fmt.Errorf("execution: log of %s: %w", component, err)
	}
	return out, nil
}

// restartSeconds is how long a container has to be ready after a restart.
const restartSeconds = 120

// Restart starts the container of component again, for a change that the application only reads when it starts.
func (s *System) Restart(ctx context.Context, component string) error {
	if err := s.compose(nil).Restart(ctx, component, restartSeconds); err != nil {
		return fmt.Errorf("execution: restart %s: %w", component, err)
	}
	return nil
}

// WebComponent returns the component or service that runs the application: the one of the web interface, or the backend
// behind a gateway, which has neither the code nor its commands.
func (s *System) WebComponent() string { return cmp.Or(s.App, s.Web) }

// WebFolder returns the folder of the project where WebComponent is, or "" when it is its root.
func (s *System) WebFolder() string { return s.Folder }

// WebFramework returns the framework of WebComponent, or "".
func (s *System) WebFramework() string { return s.Framework }
