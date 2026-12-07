package openapi

import (
	"strings"

	"go.yaml.in/yaml/v3"
)

const maxRefDepth = 8

// constraint keywords imported as rule:<keyword>.
var constraints = []string{"maxLength", "minLength", "pattern", "minimum", "maximum"}

// resolve follows a local $ref ("#/components/schemas/X", "#/definitions/X") of the document.
func (d *document) resolve(n *yaml.Node) *yaml.Node {
	for range maxRefDepth {
		ref := scalar(get(n, "$ref"))
		if ref == "" || !strings.HasPrefix(ref, "#/") {
			return n
		}
		cur := d.root
		for _, part := range strings.Split(ref[2:], "/") {
			cur = get(cur, strings.NewReplacer("~1", "/", "~0", "~").Replace(part))
		}
		if cur == nil {
			return n
		}
		n = cur
	}
	return n
}

// schemaFacts emits the facts of one field: its type and its constraints. node is the schema; at is the node that
// the evidence points to (the property or parameter).
func (d *document) schemaFacts(subject string, node, at *yaml.Node, required bool) {
	node = d.resolve(node)
	if required {
		d.add(subject, "required", "true", at)
	}
	if t := scalar(get(node, "type")); t != "" {
		d.add(subject, "type", t, at)
	}
	for _, c := range constraints {
		if v := scalar(get(node, c)); v != "" {
			d.add(subject, "rule:"+c, v, at)
		}
	}
	if en := get(node, "enum"); en != nil && en.Kind == yaml.SequenceNode {
		vals := make([]string, 0, len(en.Content))
		for _, v := range en.Content {
			vals = append(vals, v.Value)
		}
		d.add(subject, "rule:enum", strings.Join(vals, ","), at)
	}
}

// objectFacts emits the facts of the properties of an object schema as fields of scope.
func (d *document) objectFacts(scope string, schema *yaml.Node) {
	schema = d.resolve(schema)
	required := map[string]bool{}
	if req := get(schema, "required"); req != nil {
		for _, r := range req.Content {
			required[r.Value] = true
		}
	}
	keys, vals := entries(get(schema, "properties"))
	for i, k := range keys {
		d.schemaFacts("field:"+scope+"."+k.Value, vals[i], k, required[k.Value])
	}
}
