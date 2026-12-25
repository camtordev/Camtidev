package pack

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Paths inside the replica container and names of the package.
const (
	// ReplicaService is the compose service of the replica server, which also runs the agent.
	ReplicaService = "bunji-replica"
	// ReplicaPort is the port the replica listens on inside its container.
	ReplicaPort = 8080
	// PackageMount is where the package folder is mounted, read only, in the replica container.
	PackageMount = "/bunji/package"
	// DeployMount is where the deployment folder (deploy.yml and the replica state) is mounted.
	DeployMount = "/bunji/deploy"
	// ComposeFile, DeployFile, RecipeFile, ModelDir, DataDir, FilesDir and ImagesFile are the names of the
	// package.
	ComposeFile = "compose.yml"
	DeployFile  = "deploy.yml"
	RecipeFile  = "recipe.yml"
	ModelDir    = "model"
	DataDir     = "data"
	FilesDir    = "files"
	ImagesFile  = "images.tar"
	// DumpFile is the SQL of the data template, run by the database image on its first start.
	DumpFile = "bunji.sql"
)

// Environment variables that bunji deploy sets for compose.
const (
	EnvPort      = "BUNJI_PORT"
	EnvDeployDir = "BUNJI_DEPLOY_DIR"
)

// ErrCompose reports a system compose file the packager cannot turn into a package.
var ErrCompose = errors.New("pack: unsupported compose file")

// RenderInput is what Render needs: the compose of the run and how to pin and wire it.
type RenderInput struct {
	// System is the generated compose file of the run (execution, Railpack method).
	System []byte
	// Images maps every service of System to its image pinned by digest.
	Images map[string]string
	// Files maps a relative bind-mount source of System to its path inside the package.
	Files map[string]string
	// Web and WebPort are the service and the port the replica proxies to.
	Web     string
	WebPort int
	// Database is the service that loads the data template; empty when the system has none.
	Database string
	// Mongo is the MongoDB service, which loads its own data template; empty when the system has none.
	Mongo string
	// ReplicaImage is the image of bunji-replica, pinned by digest.
	ReplicaImage string
	// KeyEnv are the variables that may hold the key of the LLM; they pass from the host, never with a value.
	KeyEnv []string
	// DatabaseEngine is the engine of Database (postgresql or mysql).
	DatabaseEngine string
	// Sessions, when set, gives each link its own container and database; SocketProxyImage is then the image
	// of wollomatic/socket-proxy, pinned by ID.
	Sessions         *Sessions
	SocketProxyImage string
	// HooksInImage reports that the image of Web has the hooks its environment loads, so the session containers
	// load them without mounts.
	HooksInImage bool
	// SharedMongo reports sessions whose application uses MongoDB, which they do not clone.
	SharedMongo bool
	// SharedRedis reports sessions whose application uses the Redis of the deployment.
	SharedRedis bool
	// OAuth is the base URL of the login simulator of the system; the replica serves it under its own
	// domain (HU-REP-09). Empty when the system runs none.
	OAuth string
}

// Render returns compose.yml of the package: the services of the run with pinned images, no host ports and no
// run labels, the data template mounted in the database and the replica server in front (CA-EMP-01.1, 03.1).
func Render(in RenderInput) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(in.System, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	services, ok := doc["services"].(map[string]any)
	if !ok || len(services) == 0 {
		return nil, fmt.Errorf("%w: no services", ErrCompose)
	}
	delete(doc, "name")
	dropLabels(doc["networks"])
	dropLabels(doc["volumes"])
	for _, name := range slices.Sorted(maps.Keys(services)) {
		svc, ok := services[name].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: service %s", ErrCompose, name)
		}
		if err := pinService(name, svc, in); err != nil {
			return nil, err
		}
	}
	if in.Database != "" {
		db, ok := services[in.Database].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%w: database service %s", ErrCompose, in.Database)
		}
		db["volumes"] = append(asList(db["volumes"]),
			"./"+DataDir+"/"+DumpFile+":/docker-entrypoint-initdb.d/"+DumpFile+":ro")
	}
	if err := withMongoData(services, in); err != nil {
		return nil, err
	}
	if _, taken := services[ReplicaService]; taken {
		return nil, fmt.Errorf("%w: a service is already called %s", ErrCompose, ReplicaService)
	}
	services[ReplicaService] = replicaService(in, services)
	if in.OAuth != "" {
		withLoginSimulator(services[ReplicaService].(map[string]any), services)
	}
	if in.Sessions != nil {
		if err := withSessions(doc, services, in); err != nil {
			return nil, err
		}
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("pack: encode compose: %w", err)
	}
	return out, nil
}

// pinService replaces the image by its pinned reference and removes what only made sense in the run.
func pinService(name string, svc map[string]any, in RenderInput) error {
	ref, ok := in.Images[name]
	if !ok {
		return fmt.Errorf("%w: service %s has no pinned image", ErrCompose, name)
	}
	svc["image"] = ref
	svc["pull_policy"] = "never"
	if strings.Contains(ref, "@sha256:") {
		svc["pull_policy"] = "missing"
	}
	delete(svc, "build")
	delete(svc, "ports")
	delete(svc, "labels")
	delete(svc, "container_name")
	vols := asList(svc["volumes"])
	for i, v := range vols {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%w: service %s has a long volume syntax", ErrCompose, name)
		}
		src, rest, found := strings.Cut(s, ":")
		if !found || !strings.HasPrefix(src, ".") && !strings.HasPrefix(src, "/") {
			continue
		}
		dst, ok := in.Files[src]
		if !ok {
			return fmt.Errorf("%w: service %s mounts %s, which is not in the package", ErrCompose, name, src)
		}
		vols[i] = "./" + dst + ":" + rest
	}
	if len(vols) > 0 {
		svc["volumes"] = vols
	}
	return nil
}

// dropLabels removes the run labels of the top-level networks or volumes, so the sweep of later runs does not
// take the deployment for a leftover.
func dropLabels(v any) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	for _, item := range m {
		if def, ok := item.(map[string]any); ok {
			delete(def, "labels")
		}
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

// replicaService is the replica server: it verifies the package, reads deploy.yml and the state from the
// deployment folder, gets the key only from the host environment and answers the healthcheck.
func replicaService(in RenderInput, services map[string]any) map[string]any {
	env := map[string]any{}
	for _, k := range in.KeyEnv {
		env[k] = "${" + k + ":-}"
	}
	depends := map[string]any{}
	if in.Web != "" {
		depends[in.Web] = map[string]any{"condition": "service_started"}
	}
	upstream := "http://" + in.Web + ":" + strconv.Itoa(in.WebPort)
	svc := map[string]any{
		"image":       in.ReplicaImage,
		"pull_policy": "missing",
		"command": []any{"serve", "--package", PackageMount, "--config", DeployMount + "/" + DeployFile,
			"--upstream", upstream, "--listen", "0.0.0.0:" + strconv.Itoa(ReplicaPort)},
		"environment": env,
		"ports":       []any{"${" + EnvPort + ":-8080}:" + strconv.Itoa(ReplicaPort)},
		"volumes":     []any{".:" + PackageMount + ":ro", "${" + EnvDeployDir + ":?}:" + DeployMount},
		"depends_on":  depends,
		"restart":     "unless-stopped",
		"healthcheck": map[string]any{
			"test":     []any{"CMD", "wget", "-q", "-O", "/dev/null", "http://127.0.0.1:8080/__bunji/health"},
			"interval": "2s", "timeout": "3s", "retries": 30, "start_period": "3s",
		},
	}
	if !strings.Contains(in.ReplicaImage, "@sha256:") {
		svc["pull_policy"] = "never"
	}
	if nets := webNetworks(services[in.Web]); len(nets) > 0 {
		svc["networks"] = nets
	}
	return svc
}

// withLoginSimulator makes the replica serve the login simulator: the flag with its URL and its
// networks, so the replica reaches it.
func withLoginSimulator(replicaSvc, services map[string]any) {
	up := oauthUpstream(services)
	cmd, _ := replicaSvc["command"].([]any)
	replicaSvc["command"] = append(cmd, "--oauth-upstream", up)
	nets, _ := replicaSvc["networks"].(map[string]any)
	if sim, ok := services[sandbox.OIDCService].(map[string]any); ok {
		for name, def := range webNetworks(sim) {
			if nets == nil {
				nets = map[string]any{}
			}
			if _, has := nets[name]; !has {
				nets[name] = def
			}
		}
	}
	if len(nets) > 0 {
		replicaSvc["networks"] = nets
	}
}

// webNetworks returns the networks of the web service plus the default one: the replica reaches the web on an
// isolated network and publishes its port on the default one.
func webNetworks(web any) map[string]any {
	svc, ok := web.(map[string]any)
	if !ok {
		return nil
	}
	out := map[string]any{"default": map[string]any{}}
	switch nets := svc["networks"].(type) {
	case map[string]any:
		for k := range nets {
			out[k] = map[string]any{}
		}
	case []any:
		for _, k := range nets {
			if name, ok := k.(string); ok {
				out[name] = map[string]any{}
			}
		}
	default:
		return nil
	}
	return out
}

// Entry returns the service of the system that publishes a port, and that port inside the container: the replica
// proxies to it. The sandbox publishes only the entry point of the system (the gateway or the web component).
func Entry(system []byte) (service string, port int, err error) {
	var doc struct {
		Services map[string]struct {
			Ports []any `yaml:"ports"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	for _, name := range slices.Sorted(maps.Keys(doc.Services)) {
		ports := doc.Services[name].Ports
		if len(ports) == 0 {
			continue
		}
		s := fmt.Sprint(ports[0])
		target := s[strings.LastIndex(s, ":")+1:]
		target, _, _ = strings.Cut(target, "/")
		n, convErr := strconv.Atoi(target)
		if convErr != nil || n <= 0 {
			return "", 0, fmt.Errorf("%w: port %q of %s", ErrCompose, s, name)
		}
		return name, n, nil
	}
	return "", 0, fmt.Errorf("%w: no service publishes a port", ErrCompose)
}
