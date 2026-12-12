package openapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

var httpMethods = []string{"get", "put", "post", "delete", "patch", "head", "options"}

// document is one OpenAPI file being imported.
type document struct {
	rel   string
	hash  string
	lines []string
	root  *yaml.Node
	facts []analysis.Fact
}

// parse validates the document: well-formed JSON or YAML, an openapi or swagger field and a paths object.
func parse(rel string, data []byte) (*document, error) {
	var top yaml.Node
	if err := yaml.Unmarshal(data, &top); err != nil {
		return nil, fmt.Errorf("syntax error: %w", err)
	}
	if top.Kind != yaml.DocumentNode || len(top.Content) == 0 || top.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("the document is not an object")
	}
	root := top.Content[0]
	if scalar(get(root, "openapi")) == "" && scalar(get(root, "swagger")) == "" {
		return nil, errors.New("missing the openapi or swagger field")
	}
	if p := get(root, "paths"); p == nil || p.Kind != yaml.MappingNode {
		return nil, errors.New("missing the paths object")
	}
	sum := sha256.Sum256(data)
	return &document{
		rel: rel, hash: "sha256:" + hex.EncodeToString(sum[:]), root: root,
		lines: strings.Split(string(data), "\n"),
	}, nil
}

func (d *document) add(subject, predicate, value string, at *yaml.Node) {
	line := at.Line
	excerpt := ""
	if line >= 1 && line <= len(d.lines) {
		excerpt = strings.TrimSpace(d.lines[line-1])
		if len(excerpt) > 200 {
			excerpt = excerpt[:200]
		}
	}
	d.facts = append(d.facts, analysis.Fact{
		Subject: subject, Predicate: predicate, Value: value, Origin: model.OriginOpenAPI,
		Evidence: []model.Evidence{{
			Kind: model.EvidenceOpenAPI, Ref: fmt.Sprintf("%s:%d", d.rel, line), Hash: d.hash, Excerpt: excerpt,
		}},
	})
}

// importOps emits the facts of every operation of the document.
func (d *document) importOps() {
	keys, vals := entries(get(d.root, "paths"))
	for i, pk := range keys {
		shared := get(vals[i], "parameters")
		for _, m := range httpMethods {
			if op := get(vals[i], m); op != nil {
				d.operation(strings.ToUpper(m), pk.Value, op, shared)
			}
		}
	}
}

func (d *document) operation(method, uri string, op, shared *yaml.Node) {
	scope := method + " " + uri
	value := scalar(get(op, "operationId"))
	if value == "" {
		value = scope
	}
	d.add("route:"+scope, "route", value, op)
	for _, params := range []*yaml.Node{shared, get(op, "parameters")} {
		if params == nil {
			continue
		}
		for _, p := range params.Content {
			d.parameter(scope, d.resolve(deref(p)))
		}
	}
	if body := get(op, "requestBody"); body != nil {
		_, contents := entries(get(d.resolve(body), "content"))
		for _, c := range contents {
			d.objectFacts(scope, get(c, "schema"))
		}
	}
}

func (d *document) parameter(scope string, p *yaml.Node) {
	name := scalar(get(p, "name"))
	if scalar(get(p, "in")) == "body" {
		d.objectFacts(scope, get(p, "schema"))
		return
	}
	if name == "" {
		return
	}
	schema := get(p, "schema")
	if schema == nil {
		schema = p // Swagger 2 keeps type and constraints on the parameter itself
	}
	d.schemaFacts("field:"+scope+"."+name, schema, p, scalar(get(p, "required")) == "true")
}
