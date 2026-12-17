package review

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// Fingerprint returns the fingerprint of the screen, field or flow id in m, "sha256:<hex>", or ""
// when id is not in m. It changes when what the text describes changes: the route and the states of a
// screen, the definition and rules of a field, the role and steps of a flow (CA-REV-02.3).
func Fingerprint(m *model.Model, id string) string {
	var parts []string
	switch {
	case strings.HasPrefix(id, model.PrefixScreen):
		parts = screenParts(m, id)
	case strings.HasPrefix(id, model.PrefixField):
		parts = fieldParts(m, id)
	case strings.HasPrefix(id, model.PrefixFlow):
		parts = flowParts(m, id)
	}
	if parts == nil {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func screenParts(m *model.Model, id string) []string {
	i := slices.IndexFunc(m.Screens, func(s model.Screen) bool { return s.ID == id })
	if i < 0 {
		return nil
	}
	s := m.Screens[i]
	parts := []string{"screen", s.Route, s.Method, s.Title}
	var states, fields []string
	for _, st := range m.States {
		if st.Screen == id {
			states = append(states, string(st.Kind)+":"+st.Fingerprint)
		}
	}
	for _, f := range m.Fields {
		if f.Screen == id {
			fields = append(fields, f.Name+":"+f.DataType+":"+strconv.FormatBool(f.Required))
		}
	}
	slices.Sort(states)
	slices.Sort(fields)
	return append(append(parts, states...), fields...)
}

func fieldParts(m *model.Model, id string) []string {
	i := slices.IndexFunc(m.Fields, func(f model.Field) bool { return f.ID == id })
	if i < 0 {
		return nil
	}
	f := m.Fields[i]
	parts := []string{"field", f.Name, f.DataType, strconv.FormatBool(f.Required), strings.Join(f.Options, ",")}
	var rules []string
	for _, r := range m.Rules {
		if r.Field == id {
			rules = append(rules, string(r.Kind)+"("+strings.Join(r.Params, ",")+")")
		}
	}
	slices.Sort(rules)
	return append(parts, rules...)
}

func flowParts(m *model.Model, id string) []string {
	i := slices.IndexFunc(m.Flows, func(f model.Flow) bool { return f.ID == id })
	if i < 0 {
		return nil
	}
	f := m.Flows[i]
	return append([]string{"flow", f.Role}, f.Transitions...)
}
