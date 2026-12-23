package brain

import (
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// fields adds the fields of every screen with their rules; the has_field edge carries the observed error
// messages by rule kind and language.
func (b *builder) fields() {
	rules := map[string][]model.Rule{}
	for _, r := range b.m.Rules {
		rules[r.Field] = append(rules[r.Field], r)
	}
	for _, f := range b.m.Fields {
		screen, ok := b.screenOf[f.Screen]
		if !ok {
			continue
		}
		id := "field:" + strings.TrimPrefix(screen, "screen:") + "#" + f.Name
		attrs := map[string]any{"name": f.Name, "type": f.DataType, "required": f.Required}
		setList(attrs, "options", f.Options)
		b.node(id, KindField, attrs)
		messages := map[string]map[string]string{}
		for _, r := range rules[f.ID] {
			rid := ruleID(r)
			b.node(rid, KindRule, map[string]any{"rule": string(r.Kind), "params": paramsOf(r)})
			b.edge(id, RelValidatedBy, rid, nil)
			if len(r.Messages) > 0 {
				messages[string(r.Kind)] = r.Messages
			}
		}
		edgeAttrs := map[string]any{}
		if len(messages) > 0 {
			edgeAttrs["messages"] = messages
		}
		b.edge(screen, RelHasField, id, edgeAttrs)
	}
}

func ruleID(r model.Rule) string {
	return "rule:" + string(r.Kind) + "(" + strings.Join(r.Params, ",") + ")"
}

func paramsOf(r model.Rule) []string {
	if r.Params == nil {
		return []string{}
	}
	return r.Params
}
