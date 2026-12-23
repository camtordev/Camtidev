package brain

import (
	"encoding/json"
	"sort"
	"strings"
)

// view is what the HTML page of the brain shows: the graph regrouped by screen, with typed fields. Every text in it
// comes from the analyzed application and is data: the page writes it with textContent, never as markup.
type view struct {
	Lang     string            `json:"lang"`
	T        map[string]string `json:"t"`
	Project  Project           `json:"project"`
	Roles    []string          `json:"roles"`
	Coverage []Coverage        `json:"coverage,omitempty"`
	Screens  []screenView      `json:"screens"`
}

type screenView struct {
	Route     string            `json:"route"`
	Title     string            `json:"title,omitempty"`
	Method    string            `json:"method,omitempty"`
	Status    string            `json:"status,omitempty"`
	Explored  bool              `json:"explored"`
	Aliases   []string          `json:"aliases,omitempty"`
	Source    []string          `json:"source,omitempty"`
	External  []string          `json:"external,omitempty"`
	Untrusted []string          `json:"untrusted,omitempty"`
	Guards    []string          `json:"guards,omitempty"`
	Access    map[string]string `json:"access,omitempty"`
	Fields    []fieldView       `json:"fields,omitempty"`
	Links     []linkView        `json:"links,omitempty"`
}

type fieldView struct {
	Name     string                       `json:"name"`
	Type     string                       `json:"type,omitempty"`
	Required bool                         `json:"required"`
	Options  []string                     `json:"options,omitempty"`
	Rules    []string                     `json:"rules,omitempty"`
	Messages map[string]map[string]string `json:"messages,omitempty"`
}

type linkView struct {
	To          string                      `json:"to"`
	Via         string                      `json:"via,omitempty"`
	Result      string                      `json:"result,omitempty"`
	Destructive bool                        `json:"destructive,omitempty"`
	Labels      []string                    `json:"labels,omitempty"`
	Roles       []string                    `json:"roles,omitempty"`
	Locators    map[string][]map[string]any `json:"locators,omitempty"`
}

// screenAttrs are the attributes of a screen node, as Build writes them.
type screenAttrs struct {
	Route         string   `json:"route"`
	Title         string   `json:"title"`
	Method        string   `json:"method"`
	Status        string   `json:"status"`
	Explored      bool     `json:"explored"`
	Aliases       []string `json:"aliases"`
	Source        []string `json:"source"`
	External      []string `json:"external_unavailable"`
	UntrustedText []string `json:"untrusted_text"`
}

// as decodes attrs into out through JSON, so the attributes of a fresh graph and of a decoded .bto read the same.
func as(attrs map[string]any, out any) {
	data, err := json.Marshal(attrs)
	if err == nil {
		_ = json.Unmarshal(data, out)
	}
}

// newView regroups g by screen, in route order.
func newView(g Graph, lang string) view {
	v := view{Lang: lang, T: texts(lang), Project: g.Project}
	nodes := map[string]Node{}
	screens := map[string]*screenView{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
		switch n.Kind {
		case KindRole:
			v.Roles = append(v.Roles, strings.TrimPrefix(n.ID, "role:"))
		case KindScreen:
			var a screenAttrs
			as(n.Attrs, &a)
			screens[n.ID] = &screenView{Route: a.Route, Title: a.Title, Method: a.Method, Status: a.Status,
				Explored: a.Explored, Aliases: a.Aliases, Source: a.Source, External: a.External,
				Untrusted: a.UntrustedText, Access: map[string]string{}}
		case KindSystem:
			var a struct {
				Coverage []Coverage `json:"coverage"`
			}
			as(n.Attrs, &a)
			v.Coverage = a.Coverage
		}
	}
	for _, e := range g.Edges {
		addEdge(screens, nodes, g.Edges, e)
	}
	for _, s := range screens {
		v.Screens = append(v.Screens, *s)
	}
	sort.Slice(v.Screens, func(i, j int) bool { return v.Screens[i].Route < v.Screens[j].Route })
	sort.Strings(v.Roles)
	return v
}

// addEdge puts one edge of the graph on the screen it belongs to.
func addEdge(screens map[string]*screenView, nodes map[string]Node, all []Edge, e Edge) {
	switch e.Rel {
	case RelProtectedBy:
		if s := screens[e.From]; s != nil {
			s.Guards = append(s.Guards, strings.TrimPrefix(e.To, "guard:"))
		}
	case RelAccess:
		if s := screens[e.To]; s != nil {
			var a struct {
				Result string `json:"result"`
			}
			as(e.Attrs, &a)
			s.Access[strings.TrimPrefix(e.From, "role:")] = a.Result
		}
	case RelNavigatesTo:
		if s := screens[e.From]; s != nil {
			var l linkView
			as(e.Attrs, &l)
			l.To = strings.TrimPrefix(e.To, "screen:")
			s.Links = append(s.Links, l)
		}
	case RelHasField:
		if s := screens[e.From]; s != nil {
			s.Fields = append(s.Fields, fieldOf(nodes[e.To], e, all, nodes))
		}
	}
}

func fieldOf(n Node, has Edge, all []Edge, nodes map[string]Node) fieldView {
	var f fieldView
	as(n.Attrs, &f)
	var m struct {
		Messages map[string]map[string]string `json:"messages"`
	}
	as(has.Attrs, &m)
	f.Messages = m.Messages
	for _, e := range all {
		if e.From != n.ID || e.Rel != RelValidatedBy {
			continue
		}
		var r struct {
			Rule   string   `json:"rule"`
			Params []string `json:"params"`
		}
		as(nodes[e.To].Attrs, &r)
		if len(r.Params) > 0 {
			r.Rule += "(" + strings.Join(r.Params, ", ") + ")"
		}
		f.Rules = append(f.Rules, r.Rule)
	}
	sort.Strings(f.Rules)
	return f
}
