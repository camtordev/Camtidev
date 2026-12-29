package sandbox

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ErrCompose reports a docker compose command that failed.
var ErrCompose = errors.New("sandbox: docker compose failed")

// Compose drives one compose project with the docker compose CLI.
type Compose struct {
	// Project is the compose project name.
	Project string `json:"project"`
	// Files are the compose files, in order (the original first, then the override).
	Files []string `json:"files"`
	// ProjectDir is the directory relative paths of the files resolve against.
	ProjectDir string `json:"projectDir,omitempty"`

	cmd Commander
}

// NewCompose returns the driver of project.
func NewCompose(cmd Commander, project, projectDir string, files ...string) *Compose {
	return &Compose{Project: project, Files: files, ProjectDir: projectDir, cmd: cmd}
}

// WithCommander returns a copy of c that runs its commands with cmd, for a Compose decoded from JSON.
func (c Compose) WithCommander(cmd Commander) *Compose {
	c.cmd = cmd
	return &c
}

func (c *Compose) base() []string {
	args := []string{"compose", "-p", c.Project}
	if c.ProjectDir != "" {
		args = append(args, "--project-directory", c.ProjectDir)
	}
	for _, f := range c.Files {
		args = append(args, "-f", f)
	}
	return args
}

func (c *Compose) run(ctx context.Context, env []string, args ...string) (string, error) {
	out, err := c.cmd.Run(ctx, Cmd{Name: "docker", Args: append(c.base(), args...), Env: env})
	if err != nil {
		return out, fmt.Errorf("%w: %s: %w\n%s", ErrCompose, strings.Join(args, " "), err, tail(out, 4000))
	}
	return out, nil
}

// Up starts every service in the background and waits until they run or are healthy.
func (c *Compose) Up(ctx context.Context, timeoutSeconds int) error {
	_, err := c.run(ctx, nil, "up", "-d", "--wait", "--wait-timeout", strconv.Itoa(timeoutSeconds))
	return err
}

// Restart starts the container of service again, with its files as they are, and waits until it runs or is healthy.
func (c *Compose) Restart(ctx context.Context, service string, timeoutSeconds int) error {
	if _, err := c.run(ctx, nil, "restart", "--timeout", "10", service); err != nil {
		return err
	}
	_, err := c.run(ctx, nil, "up", "-d", "--no-recreate", "--no-deps", "--wait", "--wait-timeout",
		strconv.Itoa(timeoutSeconds), service)
	return err
}

// Down removes the containers, networks and volumes of the project.
func (c *Compose) Down(ctx context.Context) error {
	_, err := c.run(ctx, nil, "down", "-v", "--remove-orphans", "--timeout", "5")
	return err
}

// Services returns the services of the project, sorted.
func (c *Compose) Services(ctx context.Context) ([]string, error) {
	out, err := c.run(ctx, nil, "config", "--services")
	if err != nil {
		return nil, err
	}
	services := serviceNames(out)
	slices.Sort(services)
	return services, nil
}

// serviceName is a valid Compose service name.
var serviceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// serviceNames returns the service names of a docker compose output. The output joins stdout and stderr, and
// Compose writes warnings to stderr ("time=... level=warning msg=\"...the attribute `version` is obsolete...\""),
// so only the lines that are a whole service name count.
func serviceNames(out string) []string {
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if name := strings.TrimSpace(line); serviceName.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}

// ErrExited reports a container of the project that stopped.
var ErrExited = errors.New("sandbox: container exited")

// Exited fails with ErrExited when a container of the project has stopped.
func (c *Compose) Exited(ctx context.Context) error {
	out, err := c.run(ctx, nil, "ps", "-a", "--status", "exited", "--status", "dead", "--format", "{{.Service}}")
	if err != nil {
		return err
	}
	if stopped := serviceNames(out); len(stopped) > 0 {
		return fmt.Errorf("%w: %s", ErrExited, strings.Join(stopped, ", "))
	}
	return nil
}

// restartPolicy restarts a container that fails, up to a number of times. Unlike unless-stopped, it does not bring
// back the containers of an interrupted run when Docker starts.
const restartPolicy = "on-failure:20"

// KeepAlive makes Docker restart the containers of the project that fail from now on. It is for a system that is
// already healthy: during the start, a container that stops must be seen as a failure (Exited). The services of except
// keep their own policy: a background process also restarts when it ends well, as the queue worker of Laravel does.
func (c *Compose) KeepAlive(ctx context.Context, except ...string) error {
	args := []string{"ps", "-q"}
	if len(except) > 0 {
		services, err := c.Services(ctx)
		if err != nil {
			return err
		}
		args = append(args, slices.DeleteFunc(services, func(s string) bool { return slices.Contains(except, s) })...)
	}
	out, err := c.run(ctx, nil, args...)
	if err != nil {
		return err
	}
	var ids []string
	for _, line := range strings.Split(out, "\n") {
		if id := strings.TrimSpace(line); containerID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	update := append([]string{"update", "--restart", restartPolicy}, ids...)
	if _, err := c.cmd.Run(ctx, Cmd{Name: "docker", Args: update}); err != nil {
		return fmt.Errorf("%w: update --restart: %w", ErrCompose, err)
	}
	return nil
}

// containerID is a container ID; the output of Compose also has its warnings.
var containerID = regexp.MustCompile(`^[0-9a-f]{12,64}$`)

// Logs returns the logs of service.
func (c *Compose) Logs(ctx context.Context, service string) (string, error) {
	return c.run(ctx, nil, "logs", "--no-color", "--timestamps", service)
}

// Port returns host:port published for the container port of service.
func (c *Compose) Port(ctx context.Context, service string, port int) (string, error) {
	out, err := c.run(ctx, nil, "port", service, strconv.Itoa(port))
	if err != nil {
		return "", err
	}
	addr := strings.TrimSpace(strings.Split(strings.TrimSpace(out), "\n")[0])
	if addr == "" || strings.HasSuffix(addr, ":0") {
		return "", fmt.Errorf("%w: %s publishes no port %d", ErrCompose, service, port)
	}
	return addr, nil
}

// probeImage is the image that tests a port from inside the network of the sandbox.
const probeImage = "alpine:3"

// Probe checks that service accepts TCP connections on port from inside the closed network of the sandbox, where
// only the gateway publishes a port. It runs a throwaway container on that network.
func (c *Compose) Probe(ctx context.Context, service string, port int) error {
	_, err := c.cmd.Run(ctx, Cmd{Name: "docker", Args: []string{"run", "--rm", "--network",
		c.Project + "_" + NetworkSandbox, probeImage, "nc", "-z", "-w", "2", service, strconv.Itoa(port)}})
	if err != nil {
		return fmt.Errorf("%w: %s does not listen on port %d: %w", ErrCompose, service, port, err)
	}
	return nil
}

// Exec runs command inside the running container of service with the extra variables env.
func (c *Compose) Exec(ctx context.Context, service string, env map[string]string, command ...string) (string, error) {
	args := []string{"exec", "-T"}
	var procEnv []string
	for _, k := range slices.Sorted(maps.Keys(env)) {
		// "-e NAME" without a value copies NAME from the docker CLI environment, so values never
		// appear in the command line.
		args = append(args, "-e", k)
		procEnv = append(procEnv, k+"="+env[k])
	}
	args = append(append(args, service), command...)
	return c.run(ctx, procEnv, args...)
}

// Alone runs command in a new container of service, that has the memory of its limit for itself and is removed when it
// ends. What it writes in its files is lost, so it is only for a command that reads.
func (c *Compose) Alone(ctx context.Context, service string, command ...string) (string, error) {
	args := []string{"run", "--rm", "-T", "--no-deps", "--entrypoint", "", service}
	return c.run(ctx, nil, append(args, command...)...)
}

// killedStatus is the exit status of a process that a signal killed, as the kernel does when its container has no
// memory left.
const killedStatus = 137

// Killed reports whether the error of a command says that it was killed.
func Killed(err error) bool {
	var exit interface{ ExitCode() int }
	return errors.As(err, &exit) && exit.ExitCode() == killedStatus
}

// tail returns the last n bytes of s.
func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
