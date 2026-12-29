package sandbox

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// RunLabel is the label that marks every container, network and volume of a run.
const RunLabel = "bunji.run"

// localhostPort publishes a container port on a random port of the loopback interface only.
func localhostPort(port int) string { return fmt.Sprintf("127.0.0.1::%d", port) }

type composeFile struct {
	Name     string                    `yaml:"name,omitempty"`
	Services map[string]composeService `yaml:"services"`
	Networks map[string]composeNetwork `yaml:"networks,omitempty"`
}

type composeNetwork struct {
	Internal bool              `yaml:"internal,omitempty"`
	Labels   map[string]string `yaml:"labels,omitempty"`
	IPAM     *ipam             `yaml:"ipam,omitempty"`
}

type ipam struct {
	Config []map[string]string `yaml:"config"`
}

// serviceNetwork attaches a service to a network, optionally with a fixed address.
type serviceNetwork struct {
	IPv4 string `yaml:"ipv4_address,omitempty"`
}

type composeService struct {
	Image       string                     `yaml:"image,omitempty"`
	Entrypoint  []string                   `yaml:"entrypoint,omitempty"`
	Command     any                        `yaml:"command,omitempty"`
	Environment map[string]string          `yaml:"environment,omitempty"`
	Ports       any                        `yaml:"ports,omitempty"`
	Volumes     []string                   `yaml:"volumes,omitempty"`
	Labels      map[string]string          `yaml:"labels,omitempty"`
	DependsOn   map[string]dependency      `yaml:"depends_on,omitempty"`
	Healthcheck *healthcheck               `yaml:"healthcheck,omitempty"`
	Restart     string                     `yaml:"restart,omitempty"`
	Networks    map[string]*serviceNetwork `yaml:"networks,omitempty"`
	DNS         []string                   `yaml:"dns,omitempty"`
	MemLimit    string                     `yaml:"mem_limit,omitempty"`
	CPUs        float64                    `yaml:"cpus,omitempty"`
	PidsLimit   int                        `yaml:"pids_limit,omitempty"`
}

// run gives the service its own command. The images of Railpack have "bash -c" as entrypoint, which took only the first
// word of the command: an empty shell that ended at once, without an error. No background process ever ran. env runs
// the command as it is; an empty entrypoint would be lost in the sessions of the replica, which copy this service.
func (s *composeService) run(command string) {
	s.Entrypoint = []string{"/usr/bin/env"}
	s.Command = []string{"sh", "-c", command}
}

type dependency struct {
	Condition string `yaml:"condition"`
}

type healthcheck struct {
	Test        []string `yaml:"test"`
	Interval    string   `yaml:"interval"`
	Timeout     string   `yaml:"timeout"`
	Retries     int      `yaml:"retries"`
	StartPeriod string   `yaml:"start_period"`
}

// RenderRecipe renders the compose file that runs a Railpack recipe: its services, then each
// component with the generated environment env[component].
func RenderRecipe(project, runID string, rc recipe.Recipe, env map[string]map[string]string) ([]byte, error) {
	return RenderIsolated(project, runID, rc, env, nil)
}

// RenderIsolated renders like RenderRecipe and, when iso is not nil, isolates the sandbox (HU-EJE-09).
func RenderIsolated(project, runID string, rc recipe.Recipe, env map[string]map[string]string, iso *Isolation) (
	[]byte, error) {
	cf := composeFile{Name: project, Services: map[string]composeService{}}
	labels := map[string]string{RunLabel: runID}
	deps := map[string]dependency{}
	for _, s := range rc.Services {
		svc := composeService{Image: s.Image, Environment: escape(s.Env), Labels: labels}
		if len(s.Command) > 0 {
			svc.Command = s.Command
		}
		cond := "service_started"
		if len(s.Healthcheck) > 0 {
			svc.Healthcheck = &healthcheck{Test: s.Healthcheck, Interval: "2s", Timeout: "5s", Retries: 60,
				StartPeriod: "5s"}
			cond = "service_healthy"
		}
		loadSQL(&svc, s)
		cf.Services[s.Name] = svc
		deps[s.Name] = dependency{Condition: cond}
	}
	for _, c := range rc.Components {
		svc := composeService{Image: c.Image, Environment: escape(env[c.Name]), Labels: labels,
			Ports: []string{localhostPort(c.Port)}}
		if len(deps) > 0 {
			svc.DependsOn = deps
		}
		svc.Volumes = hookVolumes(env[c.Name])
		if c.Command != "" {
			svc.run(c.Command)
		}
		cf.Services[c.Name] = svc
	}
	addProcesses(cf.Services, rc, env, labels, deps)
	if rc.Gateway != nil {
		cf.Services[recipe.GatewayName] = gatewayService(*rc.Gateway, rc.Components, labels)
	}
	if iso != nil {
		if err := isolate(&cf, project, runID, iso); err != nil {
			return nil, err
		}
		trustSimulators(&cf, rc, iso)
	}
	out, err := yaml.Marshal(cf)
	if err != nil {
		return nil, fmt.Errorf("sandbox: render compose: %w", err)
	}
	return out, nil
}

// escape doubles every $ so compose does not interpolate the values.
func escape(env map[string]string) map[string]string {
	if len(env) == 0 {
		return nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		out[k] = strings.ReplaceAll(v, "$", "$$")
	}
	return out
}

// ProjectCompose is what the sandbox reads from the compose file of the project.
type ProjectCompose struct {
	// Services maps each service to the container ports it publishes.
	Services map[string][]int
	// Images maps each service that does not build its own to its image.
	Images map[string]string
	// EnvFiles are the files that the services take variables from (envfiles.go).
	EnvFiles []string
	// ServiceEnv are those files by service, and EnvPaths where compose has to look for them, for the services that
	// lack some.
	ServiceEnv, EnvPaths map[string][]string
}

// ParseProjectCompose reads the services of a compose file and the container ports they publish.
func ParseProjectCompose(data []byte) (ProjectCompose, error) {
	var raw struct {
		Services map[string]struct {
			Ports []any  `yaml:"ports"`
			Image string `yaml:"image"`
			Build any    `yaml:"build"`
			Env   any    `yaml:"env_file"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return ProjectCompose{}, fmt.Errorf("sandbox: parse compose: %w", err)
	}
	if len(raw.Services) == 0 {
		return ProjectCompose{}, fmt.Errorf("sandbox: compose file declares no services")
	}
	pc := ProjectCompose{Services: map[string][]int{}, Images: map[string]string{},
		ServiceEnv: map[string][]string{}}
	for name, s := range raw.Services {
		var ports []int
		for _, p := range s.Ports {
			if port := containerPort(p); port > 0 {
				ports = append(ports, port)
			}
		}
		pc.Services[name] = ports
		if files := envFiles(s.Env); len(files) > 0 {
			pc.ServiceEnv[name], pc.EnvFiles = files, append(pc.EnvFiles, files...)
		}
		if s.Build == nil && s.Image != "" {
			pc.Images[name] = s.Image
		}
	}
	return pc, nil
}

// containerPort returns the container port of a short ("8080:80/tcp") or long ({target: 80}) entry.
func containerPort(entry any) int {
	switch v := entry.(type) {
	case map[string]any:
		if t, ok := v["target"].(int); ok {
			return t
		}
		return 0
	case int:
		return v
	case string:
		spec, _, _ := strings.Cut(v, "/")
		parts := strings.Split(spec, ":")
		var port int
		if _, err := fmt.Sscanf(parts[len(parts)-1], "%d", &port); err != nil {
			return 0
		}
		return port
	default:
		return 0
	}
}

// webNames are service names that usually serve the web interface, in order of preference.
var webNames = []string{"web", "app", "frontend", "nginx", "server", "api"}

// httpPorts are container ports that usually serve HTTP, in order of preference.
var httpPorts = []int{80, 8080, 8000, 3000, 5000, 4200, 5173, 8081, 9000}

// dataPorts are the well known ports of databases, caches and brokers: a service that publishes only these is not the
// web interface (a compose file that only starts the databases of the project, like the one of Spring PetClinic).
var dataPorts = []int{1433, 1521, 2181, 3306, 5432, 5672, 6379, 9042, 9092, 11211, 15672, 27017}

// withoutDataPorts returns the ports that are not the ones of a database, a cache or a broker.
func withoutDataPorts(ports []int) []int {
	return slices.DeleteFunc(slices.Clone(ports), func(p int) bool { return slices.Contains(dataPorts, p) })
}

// WebService identifies the service that serves the web interface and its container port
// (CA-EJE-01.2): among the services that publish a port, the best known name, then the best known
// HTTP port, then the first by name.
func (pc ProjectCompose) WebService() (string, int, bool) {
	names := slices.Sorted(maps.Keys(pc.Services))
	best, bestScore, bestPort := "", -1, 0
	for _, name := range names {
		ports := withoutDataPorts(pc.Services[name])
		if len(ports) == 0 {
			continue
		}
		port, score := ports[0], 0
		for _, p := range ports {
			if i := slices.Index(httpPorts, p); i >= 0 {
				port, score = p, 100-i
				break
			}
		}
		if i := slices.Index(webNames, name); i >= 0 {
			score += 1000 - 10*i
		}
		if score > bestScore {
			best, bestScore, bestPort = name, score, port
		}
	}
	return best, bestPort, best != ""
}

// RenderOverride renders the override file for the compose file of the project: the web service
// publishes its port on a random loopback port, other services publish none, and every service
// carries the run label. The original file stays untouched (CA-EJE-01.1).
func RenderOverride(pc ProjectCompose, web string, port int, runID string) ([]byte, error) {
	var b strings.Builder
	b.WriteString("services:\n")
	for _, name := range slices.Sorted(maps.Keys(pc.Services)) {
		fmt.Fprintf(&b, "  %q:\n    labels:\n      %s: %q\n", name, RunLabel, runID)
		switch {
		case name == web:
			fmt.Fprintf(&b, "    ports: !override\n      - %q\n", localhostPort(port))
		case len(pc.Services[name]) > 0:
			b.WriteString("    ports: !reset []\n")
		}
		if files := pc.EnvPaths[name]; len(files) > 0 {
			b.WriteString("    env_file: !override\n")
			for _, file := range files {
				fmt.Fprintf(&b, "      - %q\n", file)
			}
		}
	}
	return []byte(b.String()), nil
}

// processNames are the services of the background processes of the recipe.
func processNames(rc recipe.Recipe) []string {
	out := make([]string, 0, len(rc.Processes))
	for _, p := range rc.Processes {
		out = append(out, p.Name)
	}
	return out
}

// addProcesses adds the background processes of the recipe: each one starts from the image of its component, with
// the same environment and its own command, and restarts if it stops (HU-EJE-07).
func addProcesses(services map[string]composeService, rc recipe.Recipe, env map[string]map[string]string,
	labels map[string]string, deps map[string]dependency) {
	for _, p := range rc.Processes {
		c, ok := rc.Component(p.Component)
		if !ok {
			continue
		}
		svc := composeService{Image: c.Image, Environment: escape(env[c.Name]), Labels: labels,
			Restart: "unless-stopped", Volumes: hookVolumes(env[c.Name])}
		svc.run(p.Command)
		if len(deps) > 0 {
			svc.DependsOn = deps
		}
		services[p.Name] = svc
	}
}
