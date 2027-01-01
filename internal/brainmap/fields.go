package brainmap

import (
	"cmp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/live"
)

// fields joins the fields of a screen by their name.
func (b *builder) fields(p string, r *codemap.Route, page *live.Page) {
	var inCode []codemap.Field
	var inApp []live.Field
	if r != nil {
		inCode = r.Fields
	}
	if page != nil {
		inApp = page.Fields
	}
	done := map[string]bool{}
	for _, a := range inApp {
		var c *codemap.Field
		if i := slices.IndexFunc(inCode, func(x codemap.Field) bool { return base(x.Name) == base(a.Name) }); i >= 0 {
			c = &inCode[i]
			done[c.Name] = true
		}
		if c == nil {
			b.received = b.receivedBy(page, a.Name)
		}
		b.field(p, a.Name, c, &a)
		b.received = nil
	}
	for _, c := range inCode {
		if !done[c.Name] {
			b.field(p, c.Name, &c, nil)
		}
	}
}

// receivedBy returns the rules of the server for a field that only the screen shows: the ones of the request that its
// button sends.
func (b *builder) receivedBy(page *live.Page, name string) []codemap.Rule {
	if b.in.Code == nil {
		return nil
	}
	for _, e := range page.Elements {
		m, to, ok := strings.Cut(e.Submits, " ")
		if !ok || !slices.Contains(e.Fills, name) {
			continue
		}
		for _, r := range b.in.Code.Routes {
			if r.Page || r.Method != m || shape(r.Path) != shape(b.writePath(m, to)) {
				continue
			}
			for _, f := range r.Fields {
				if base(f.Name) == base(name) {
					return f.Rules
				}
			}
		}
	}
	return nil
}

func base(s string) string {
	s = strings.TrimSuffix(s, "[]")
	if i := strings.LastIndexByte(s, '['); i > 0 && strings.HasSuffix(s, "]") {
		return s[i+1 : len(s)-1]
	}
	return s
}

func (b *builder) field(p, name string, c *codemap.Field, a *live.Field) {
	id := "field:" + p + "#" + name
	rec := bto.Record{ID: id, Kind: "field", Status: status(c != nil, a != nil), Screen: screenID(p), Name: name}
	var app bto.Source
	if a != nil {
		app = bto.Source{From: "app", Capture: a.Capture, Box: a.Box}
		rec.Src, rec.Label, rec.Type, rec.Options = append(rec.Src, app), a.Label, a.Type, a.Options
		if a.State != "" {
			rec.State = b.stateID(p, a.State)
		}
	}
	if c != nil {
		rec.Src = append(rec.Src, code(c.Ref))
		rec.Label, rec.Type = cmp.Or(rec.Label, c.Label), cmp.Or(rec.Type, c.Type, "text")
		if len(rec.Options) == 0 {
			rec.Options = c.Options
		}
	}
	b.add(rec)
	var fromCode, fromApp []codemap.Rule
	if c != nil {
		fromCode = c.Rules
	}
	if c == nil {
		fromCode = b.received
	}
	if a != nil {
		fromApp = pageRules(a)
	}
	b.rules(p, name, fromCode, fromApp, app)
}

// pageRules are the checks that the browser makes by itself.
func pageRules(a *live.Field) []codemap.Rule {
	var out []codemap.Rule
	if a.Required {
		out = append(out, codemap.Rule{Type: "required"})
	}
	if v := number(a.MinLength); v != "" {
		out = append(out, codemap.Rule{Type: "minLength", Value: v})
	}
	if v := number(a.MaxLength); v != "" {
		out = append(out, codemap.Rule{Type: "maxLength", Value: v})
	}
	if a.Type == "email" || a.Type == "url" {
		out = append(out, codemap.Rule{Type: a.Type})
	}
	if a.Pattern != "" {
		out = append(out, codemap.Rule{Type: "pattern", Value: a.Pattern})
	}
	for _, r := range a.Observed {
		i := slices.IndexFunc(out, func(x codemap.Rule) bool { return x.Type == r.Type })
		if i < 0 {
			out = append(out, codemap.Rule{Type: r.Type, Value: r.Value, Message: r.Message})
		} else if out[i].Message == "" {
			out[i].Message = r.Message
		}
	}
	return out
}

func (b *builder) rules(p, name string, inCode, inApp []codemap.Rule, app bto.Source) {
	base := "rule:" + p + "#" + name + ":"
	add := func(r bto.Record) {
		r.Kind, r.Field = "rule", "field:"+p+"#"+name
		r.ID = base + r.Type
		if _, taken := b.at[r.ID]; taken { // Two rules of the same type, such as two patterns.
			r.ID += ":" + r.Value
		}
		b.add(r)
	}
	matched := map[int]bool{}
	for _, c := range inCode {
		r := bto.Record{Status: bto.Code, Type: c.Type, Value: c.Value, Message: c.Message,
			Src: []bto.Source{code(c.Ref)}}
		if c.AI {
			r.Status, r.Src = bto.AI, []bto.Source{{From: "ai", Ref: c.Ref}}
		}
		for i, a := range inApp {
			if a.Type != c.Type || matched[i] {
				continue
			}
			matched[i] = true
			r.Status, r.Src, r.Message = bto.Both, append(r.Src, app), cmp.Or(r.Message, a.Message)
			if a.Value != c.Value && a.Type != "pattern" {
				r.Status, r.ValueApp = bto.Conflict, a.Value
			}
			break
		}
		add(r)
	}
	for i, a := range inApp {
		if !matched[i] {
			add(bto.Record{Status: bto.App, Type: a.Type, Value: a.Value, Message: a.Message,
				Src: []bto.Source{app}})
		}
	}
}
