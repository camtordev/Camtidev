package pack_test

import (
	"bytes"
	"errors"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/pack"
)

// systemCompose is shaped like the compose that the sandbox renders for an isolated Railpack run.
const systemCompose = `name: bunji-flar-1234
services:
  db:
    image: postgres:16
    environment:
      POSTGRES_PASSWORD: bunji
    labels:
      bunji.run: r1
    networks:
      sandbox: null
  web:
    image: bunji-flar-web:r1
    environment:
      APP_KEY: base64:abc
    labels:
      bunji.run: r1
    depends_on:
      db:
        condition: service_healthy
    networks:
      sandbox: null
  gateway:
    image: caddy:2
    ports:
      - 127.0.0.1::8080
    volumes:
      - ./Caddyfile:/etc/caddy/Caddyfile:ro
    labels:
      bunji.run: r1
    networks:
      sandbox: null
      edge: null
networks:
  sandbox:
    internal: true
    labels:
      bunji.run: r1
  edge:
    labels:
      bunji.run: r1
`

func renderInput() pack.RenderInput {
	return pack.RenderInput{
		System: []byte(systemCompose),
		Images: map[string]string{
			"db":      "postgres@sha256:" + hex64("a"),
			"web":     "sha256:" + hex64("b"),
			"gateway": "caddy@sha256:" + hex64("c"),
		},
		Files:        map[string]string{"./Caddyfile": "files/Caddyfile"},
		Web:          "gateway",
		WebPort:      8080,
		Database:     "db",
		ReplicaImage: "sha256:" + hex64("d"),
		KeyEnv:       []string{"ANTHROPIC_API_KEY"},
	}
}

func hex64(c string) string { return string(bytes.Repeat([]byte(c), 64)) }

type renderedCompose struct {
	Name     string                    `yaml:"name"`
	Services map[string]map[string]any `yaml:"services"`
	Networks map[string]map[string]any `yaml:"networks"`
}

func render(t *testing.T) renderedCompose {
	t.Helper()
	out, err := pack.Render(renderInput())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	var doc renderedCompose
	if err := yaml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("parse: %v\n%s", err, out)
	}
	return doc
}

func TestRenderDropsWhatBelongsToTheRun(t *testing.T) {
	doc := render(t)
	if doc.Name != "" {
		t.Errorf("the run project name stays: %q", doc.Name)
	}
	for name, svc := range doc.Services {
		for _, k := range []string{"labels", "build", "container_name"} {
			if _, ok := svc[k]; ok {
				t.Errorf("service %s keeps %s", name, k)
			}
		}
		if _, ok := svc["ports"]; ok && name != pack.ReplicaService {
			t.Errorf("service %s publishes a port", name)
		}
	}
	for name, def := range doc.Networks {
		if _, ok := def["labels"]; ok {
			t.Errorf("network %s keeps the run label", name)
		}
	}
}

func TestRenderPinsImagesAndMountsTheData(t *testing.T) {
	doc := render(t)
	web := doc.Services["web"]
	if web["image"] != "sha256:"+hex64("b") || web["pull_policy"] != "never" {
		t.Errorf("web image = %v, pull_policy = %v", web["image"], web["pull_policy"])
	}
	if doc.Services["db"]["pull_policy"] != "missing" {
		t.Errorf("a digest reference may be pulled: %v", doc.Services["db"]["pull_policy"])
	}
	if vols := doc.Services["gateway"]["volumes"].([]any); vols[0] != "./files/Caddyfile:/etc/caddy/Caddyfile:ro" {
		t.Errorf("gateway volumes = %v", vols)
	}
	want := "./data/bunji.sql:/docker-entrypoint-initdb.d/bunji.sql:ro"
	if vols := doc.Services["db"]["volumes"].([]any); vols[0] != want {
		t.Errorf("db volumes = %v", vols)
	}
}

func TestRenderAddsTheReplica(t *testing.T) {
	replica := render(t).Services[pack.ReplicaService]
	if replica == nil {
		t.Fatal("no replica service")
	}
	cmd := replica["command"].([]any)
	if !contains(cmd, "http://gateway:8080") || !contains(cmd, pack.PackageMount) {
		t.Errorf("replica command = %v", cmd)
	}
	if _, ok := replica["networks"].(map[string]any)["edge"]; !ok {
		t.Errorf("replica networks = %v", replica["networks"])
	}
	if env := replica["environment"].(map[string]any); env["ANTHROPIC_API_KEY"] != "${ANTHROPIC_API_KEY:-}" {
		t.Errorf("the key must come from the host only: %v", env)
	}
}

func contains(l []any, s string) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

// T-EMP-03.1: the compose of the package carries no key, even when the host has one.
func TestEMP03_1_ComposeHasNoKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-test-SECRETO")
	out, err := pack.Render(renderInput())
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if bytes.Contains(out, []byte("sk-test-SECRETO")) {
		t.Fatalf("the compose of the package holds the key:\n%s", out)
	}
}

func TestRenderRejectsWhatItCannotPackage(t *testing.T) {
	cases := map[string]func(*pack.RenderInput){
		"unpinned service": func(in *pack.RenderInput) { delete(in.Images, "web") },
		"file outside":     func(in *pack.RenderInput) { in.Files = nil },
		"no services":      func(in *pack.RenderInput) { in.System = []byte("services: {}\n") },
		"unknown database": func(in *pack.RenderInput) { in.Database = "mysql" },
		"absolute mount": func(in *pack.RenderInput) {
			in.System = []byte("services:\n  web:\n    image: x\n    volumes:\n      - /etc:/host-etc\n")
			in.Images = map[string]string{"web": "sha256:" + hex64("b")}
			in.Database = ""
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			in := renderInput()
			change(&in)
			if _, err := pack.Render(in); !errors.Is(err, pack.ErrCompose) {
				t.Fatalf("err = %v, want ErrCompose", err)
			}
		})
	}
}

func TestEntryIsThePublishedService(t *testing.T) {
	name, port, err := pack.Entry([]byte(systemCompose))
	if err != nil || name != "gateway" || port != 8080 {
		t.Fatalf("Entry = %s, %d, %v", name, port, err)
	}
	if _, _, err := pack.Entry([]byte("services:\n  a:\n    image: x\n")); !errors.Is(err, pack.ErrCompose) {
		t.Fatalf("err = %v, want ErrCompose", err)
	}
}
