package pack

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/replica"
)

// Services and names of a deployment with a session per link (HU-REP-01, HU-REP-11).
const (
	// GuardService checks every container the replica creates, in front of SocketProxyService.
	GuardService = "bunji-docker-guard"
	// SocketProxyService is wollomatic/socket-proxy: the only service that mounts the Docker socket.
	SocketProxyService = "bunji-socket-proxy"
	// GuardPort is the port of the guard and of the socket proxy.
	GuardPort = "2375"
	// SessionFile is the recipe of the session containers inside the package.
	SessionFile = replica.SessionFile
	// TemplateProfile keeps the web service of the system from starting: the replica starts one per
	// session and the database stays free of connections, as a template must.
	TemplateProfile = "bunji-template"
	dockerNet       = "bunji-docker"
	socketNet       = "bunji-socket"
)

// Environment variables that bunji deploy sets for a deployment with sessions.
const (
	EnvProject   = "BUNJI_PROJECT"
	EnvDockerGID = "BUNJI_DOCKER_GID"
)

// Sessions turns on one container and one database per link. Every value is of the sandbox: the
// database credentials and the test users are never real ones.
type Sessions struct {
	// SocketProxyImage is a local image of wollomatic/socket-proxy.
	SocketProxyImage string
	// Web and WebPort are the component of the application, which each session runs, and its port. Empty takes the
	// service that publishes the port of the system: right only when no gateway stands in front.
	Web     string
	WebPort int
	// Roles are the roles with their test user; DefaultRole is the one a session starts with.
	Roles       []replica.RoleLogin
	DefaultRole string
	LoginPath   string
	// DBName, DBUser, DBPassword and DBPort are the sandbox database the sessions clone.
	DBName, DBUser, DBPassword string
	DBPort                     int
}

// sessionNetwork is the network the session containers join: the first internal network of the web
// service, so they have no way out; "default" when it has none.
func sessionNetwork(doc map[string]any, web map[string]any) string {
	top, _ := doc["networks"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(webNetworks(web))) {
		if def, ok := top[name].(map[string]any); ok && def["internal"] == true {
			return name
		}
	}
	return "default"
}

// withSessions changes a rendered deployment so the replica starts a session per link: the web service
// only stays as the template of the session containers, the replica reaches Docker through the guard and
// the socket proxy, and only the socket proxy mounts the socket.
func withSessions(doc, services map[string]any, in RenderInput) error {
	web, ok := services[in.Web].(map[string]any)
	if !ok {
		return fmt.Errorf("%w: web service %s", ErrCompose, in.Web)
	}
	web["profiles"] = []any{TemplateProfile}
	network := sessionNetwork(doc, web)
	project := "${" + EnvProject + ":?}"
	rep := services[ReplicaService].(map[string]any)
	rep["command"] = []any{"serve", "--package", PackageMount, "--config", DeployMount + "/" + DeployFile,
		"--sessions", PackageMount + "/" + SessionFile, "--listen", "0.0.0.0:" + fmt.Sprint(ReplicaPort)}
	env := rep["environment"].(map[string]any)
	env["DOCKER_HOST"] = "tcp://" + GuardService + ":" + GuardPort
	env[EnvProject] = project
	env["BUNJI_SESSION_NETWORK"] = project + "_" + network
	depends := map[string]any{GuardService: map[string]any{"condition": "service_started"}}
	if db := in.clonedService(); db != "" {
		depends[db] = map[string]any{"condition": "service_started"}
	}
	rep["depends_on"] = depends
	nets, _ := rep["networks"].(map[string]any)
	if nets == nil {
		nets = map[string]any{"default": map[string]any{}}
	}
	nets[dockerNet] = map[string]any{}
	rep["networks"] = nets
	services[GuardService] = guardService(in, guardScope(in, project), project+"_"+network)
	services[SocketProxyService] = socketProxyService(in)
	top, _ := doc["networks"].(map[string]any)
	if top == nil {
		top = map[string]any{}
	}
	top[dockerNet] = map[string]any{"internal": true}
	top[socketNet] = map[string]any{"internal": true}
	doc["networks"] = top
	return nil
}

func guardService(in RenderInput, project, network string) map[string]any {
	return map[string]any{
		"image": in.ReplicaImage, "pull_policy": pullPolicy(in.ReplicaImage),
		"command": []any{"docker-guard", "--sessions", PackageMount + "/" + SessionFile, "--project", project,
			"--config", DeployMount + "/" + DeployFile,
			"--upstream", "http://" + SocketProxyService + ":" + GuardPort, "--listen", "0.0.0.0:" + GuardPort},
		"environment": map[string]any{"BUNJI_SESSION_NETWORK": network},
		"volumes":     []any{".:" + PackageMount + ":ro", "${" + EnvDeployDir + ":?}:" + DeployMount + ":ro"},
		"networks":    map[string]any{dockerNet: map[string]any{}, socketNet: map[string]any{}},
		"read_only":   true, "cap_drop": []any{"ALL"}, "security_opt": []any{"no-new-privileges:true"},
		"restart": "unless-stopped",
	}
}

func socketProxyService(in RenderInput) map[string]any {
	project := "${" + EnvProject + ":?}"
	command := []any{"-listenip=0.0.0.0", "-proxyport=" + GuardPort,
		"-allowfrom=" + GuardService, "-shutdowngracetime=5"}
	// The project is only known at deploy time: compose puts it in place of the placeholder, and every
	// other $ of the regular expressions is escaped for compose.
	const placeholder = "BUNJIPROJECTPLACEHOLDER"
	for _, f := range replica.WollomaticFlags(placeholder + "-" + in.clonedService() + "-") {
		f = strings.ReplaceAll(f, "$", "$$")
		command = append(command, strings.ReplaceAll(f, placeholder, project))
	}
	return map[string]any{
		"image": in.SocketProxyImage, "pull_policy": pullPolicy(in.SocketProxyImage),
		"command": command, "group_add": []any{"${" + EnvDockerGID + ":?}"},
		"volumes":   []any{"/var/run/docker.sock:/var/run/docker.sock:ro"},
		"networks":  map[string]any{socketNet: map[string]any{}},
		"read_only": true, "cap_drop": []any{"ALL"}, "security_opt": []any{"no-new-privileges:true"},
		"restart": "unless-stopped",
	}
}

func pullPolicy(ref string) string {
	if strings.Contains(ref, "@sha256:") {
		return "missing"
	}
	return "never"
}

// SessionSpec returns session.json: the web service of the system as the template of the session
// containers, with the sandbox database to clone and the test users.
func SessionSpec(in RenderInput) ([]byte, error) {
	web, err := readWebService(in.System, in.Web)
	if err != nil {
		return nil, err
	}
	if in.Sessions == nil {
		return nil, fmt.Errorf("%w: no sessions for %s", ErrCompose, in.Web)
	}
	s := in.Sessions
	spec := replica.SessionSpec{Image: in.Images[in.Web], DNS: web.DNS,
		Env:        sessionEnvironment(environment(web.Environment), in),
		Entrypoint: words(web.Entrypoint), Cmd: words(web.Command), WorkingDir: web.WorkingDir, User: web.User,
		Port: in.WebPort, Roles: s.Roles, DefaultRole: s.DefaultRole, LoginPath: s.LoginPath}
	if in.Database != "" {
		spec.Database = &replica.SessionDB{Service: in.Database, Engine: in.DatabaseEngine, Name: s.DBName,
			User: s.DBUser, Password: s.DBPassword, Port: s.DBPort}
	}
	if in.clonesMongo() {
		spec.Mongo = &replica.SessionMongo{Service: in.Mongo, Port: mongoPort, Template: initFolder + MongoDumpFile}
	}
	return json.MarshalIndent(spec, "", "  ")
}

// environment reads the environment of a compose service, as a map or as a list of KEY=value.
func environment(v any) map[string]string {
	out := map[string]string{}
	switch env := v.(type) {
	case map[string]any:
		for k, val := range env {
			if val != nil {
				out[k] = unescape(fmt.Sprint(val))
			}
		}
	case []any:
		for _, item := range env {
			if k, val, ok := strings.Cut(fmt.Sprint(item), "="); ok {
				out[k] = unescape(val)
			}
		}
	}
	return out
}

// unescape undoes the $$ with which a compose file writes a plain $.
func unescape(s string) string { return strings.ReplaceAll(s, "$$", "$") }

// words reads an entrypoint or a command of compose, as a list or as a shell string.
func words(v any) []string {
	switch w := v.(type) {
	case string:
		return []string{"/bin/sh", "-c", unescape(w)}
	case []any:
		out := make([]string, 0, len(w))
		for _, item := range w {
			out = append(out, unescape(fmt.Sprint(item)))
		}
		return out
	}
	return nil
}
