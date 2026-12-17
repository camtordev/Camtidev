package pack_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

func sessionInput() pack.RenderInput {
	in := renderInput()
	in.Web, in.WebPort, in.DatabaseEngine = "web", 8080, "postgresql"
	in.SocketProxyImage = "wollomatic/socket-proxy@sha256:" + hex64("e")
	in.Sessions = &pack.Sessions{Roles: []replica.RoleLogin{{Name: "admin", Login: "a@demo.test", Password: "x"}},
		DefaultRole: "admin", DBName: "app", DBUser: "sandbox", DBPassword: "sandbox", DBPort: 5432}
	return in
}

// TestRenderSessions covers the deployment of HU-REP-01 and HU-REP-11: the web service only stays as the
// template, the replica starts sessions through the guard, and only the socket proxy mounts the socket.
func TestRenderSessions(t *testing.T) {
	out, err := pack.Render(sessionInput())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc renderedCompose
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatal(err)
	}
	if p := doc.Services["web"]["profiles"]; p == nil {
		t.Error("the web service still starts with the deployment")
	}
	rep := doc.Services[pack.ReplicaService]
	cmd := rep["command"].([]any)
	if !contains(cmd, "--sessions") || contains(cmd, "--upstream") {
		t.Errorf("replica command = %v", cmd)
	}
	env := rep["environment"].(map[string]any)
	if env["DOCKER_HOST"] != "tcp://bunji-docker-guard:2375" ||
		env["BUNJI_SESSION_NETWORK"] != "${BUNJI_PROJECT:?}_sandbox" {
		t.Errorf("replica environment = %v", env)
	}
	for name, svc := range doc.Services {
		vols, _ := svc["volumes"].([]any)
		mounts := slices.ContainsFunc(vols, func(v any) bool { return strings.Contains(v.(string), "docker.sock") })
		if mounts != (name == pack.SocketProxyService) {
			t.Errorf("service %s mounts the socket: %v", name, mounts)
		}
	}
	proxy := doc.Services[pack.SocketProxyService]
	if _, ok := proxy["ports"]; ok {
		t.Error("the socket proxy publishes a port")
	}
	if nets := proxy["networks"].(map[string]any); len(nets) != 1 {
		t.Errorf("socket proxy networks = %v", nets)
	}
	pcmd := proxy["command"].([]any)
	if !contains(pcmd, "-allowfrom=bunji-docker-guard") {
		t.Errorf("socket proxy command = %v", pcmd)
	}
	for _, n := range []string{"bunji-docker", "bunji-socket"} {
		if doc.Networks[n]["internal"] != true {
			t.Errorf("network %s = %v", n, doc.Networks[n])
		}
	}
}

// TestSessionSpecFromTheWebService checks session.json: the image, the environment and the port of the web
// service, the sandbox database and the test users.
func TestSessionSpecFromTheWebService(t *testing.T) {
	b, err := pack.SessionSpec(sessionInput())
	if err != nil {
		t.Fatal(err)
	}
	var spec replica.SessionSpec
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	if spec.Image != "sha256:"+hex64("b") || spec.Port != 8080 || spec.Env["APP_KEY"] != "base64:abc" {
		t.Errorf("spec = %+v", spec)
	}
	if spec.Database == nil || spec.Database.Engine != "postgresql" || spec.Database.Name != "app" {
		t.Errorf("database = %+v", spec.Database)
	}
	if len(spec.Roles) != 1 || spec.DefaultRole != "admin" {
		t.Errorf("roles = %+v", spec.Roles)
	}
}
