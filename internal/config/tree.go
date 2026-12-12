package config

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// document is the parsed file: the root mapping node, the JSON instance validated against the
// schema and an index from instance locations to their nodes, to report lines.
type document struct {
	root     *yaml.Node
	instance any
	index    map[string]entry
}

// entry locates one value of the instance in the file.
type entry struct {
	// value is the node of the value.
	value *yaml.Node
	// keyLine is the line of the mapping key that holds the value; 0 for sequence items and the root.
	keyLine int
	// inSeq tells whether the value is an item of a sequence, so its location token is an index.
	inSeq bool
}

// parseTree parses data into YAML nodes and builds the instance and its index. An empty file is an
// empty mapping.
func parseTree(data []byte) (*document, error) {
	var file yaml.Node
	if err := yaml.Unmarshal(data, &file); err != nil {
		// A syntax error message reads "yaml: line 7: ..."; the line goes to the issue.
		yamlLine := regexp.MustCompile(`^yaml: (?:line (\d+): )?`)
		issue := Issue{Line: 1, Message: yamlLine.ReplaceAllString(err.Error(), "")}
		if m := yamlLine.FindStringSubmatch(err.Error()); m != nil && m[1] != "" {
			issue.Line, _ = strconv.Atoi(m[1])
		}
		return nil, invalid(issue)
	}
	doc := &document{index: map[string]entry{}, instance: map[string]any{}}
	if len(file.Content) == 0 {
		return doc, nil
	}
	doc.root = resolve(file.Content[0])
	instance, err := doc.convert(doc.root, nil, entry{value: doc.root})
	if err != nil {
		return nil, err
	}
	doc.instance = instance
	return doc, nil
}

// convert turns node into a JSON value (map[string]any, []any, string, bool, json.Number or nil) and
// records every location in the index.
func (d *document) convert(node *yaml.Node, path []string, e entry) (any, error) {
	node = resolve(node)
	e.value = node
	d.index[locationKey(path)] = e
	switch node.Kind {
	case yaml.MappingNode:
		return d.convertMapping(node, path)
	case yaml.SequenceNode:
		items := make([]any, 0, len(node.Content))
		for i, item := range node.Content {
			v, err := d.convert(item, appendPath(path, strconv.Itoa(i)), entry{inSeq: true})
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		return items, nil
	default:
		return scalar(node), nil
	}
}

func (d *document) convertMapping(node *yaml.Node, path []string) (any, error) {
	out := make(map[string]any, len(node.Content)/2)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key := resolve(node.Content[i])
		if _, dup := out[key.Value]; dup {
			return nil, invalid(Issue{
				Line: key.Line, Field: fieldName(d, appendPath(path, key.Value)), Message: "duplicated field",
			})
		}
		v, err := d.convert(node.Content[i+1], appendPath(path, key.Value), entry{keyLine: key.Line})
		if err != nil {
			return nil, err
		}
		out[key.Value] = v
	}
	return out, nil
}

// scalar converts a scalar node by its resolved tag; timestamps and binaries stay strings.
func scalar(node *yaml.Node) any {
	switch node.ShortTag() {
	case "!!null":
		return nil
	case "!!bool":
		var b bool
		if node.Decode(&b) == nil {
			return b
		}
	case "!!int":
		var n int64
		if node.Decode(&n) == nil {
			return json.Number(strconv.FormatInt(n, 10))
		}
	case "!!float":
		var f float64
		if node.Decode(&f) == nil {
			if s := strconv.FormatFloat(f, 'g', -1, 64); json.Valid([]byte(s)) {
				return json.Number(s)
			}
		}
	}
	return node.Value
}

// resolve follows aliases to the anchored node.
func resolve(node *yaml.Node) *yaml.Node {
	for node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	return node
}

// line returns the best line for a location: its key when it has one, else its value.
func (d *document) line(path []string) int {
	e, ok := d.index[locationKey(path)]
	switch {
	case !ok && len(path) == 0:
		return 1
	case !ok:
		return d.line(parent(path))
	case e.keyLine > 0:
		return e.keyLine
	case e.value != nil:
		return e.value.Line
	default:
		return 1
	}
}

// fieldName renders a location as the dev writes it: llm.model, roles[0].users[1].password.
func fieldName(d *document, path []string) string {
	var b strings.Builder
	for i, tok := range path {
		if e, ok := d.index[locationKey(path[:i+1])]; ok && e.inSeq {
			b.WriteString("[" + tok + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(tok)
	}
	return b.String()
}

func locationKey(path []string) string { return strings.Join(path, "\x00") }

func parent(path []string) []string {
	if len(path) == 0 {
		return nil
	}
	return path[:len(path)-1]
}

// appendPath returns path plus tok without aliasing the backing array of path.
func appendPath(path []string, tok string) []string {
	out := make([]string, len(path), len(path)+1)
	copy(out, path)
	return append(out, tok)
}
