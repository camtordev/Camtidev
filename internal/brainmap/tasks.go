package brainmap

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
)

// tasks finds how to do each thing that the system lets do: the shortest way from the first screen of a role to the
// form, its fields and its button. It walks the map, so no step can be invented.
func (b *builder) tasks() {
	if b.in.App == nil {
		return
	}
	ids := map[string]bto.Record{}
	byScreen := map[string][]bto.Record{}
	for _, r := range b.records {
		ids[r.ID] = r
		if r.Kind == "element" || r.Kind == "field" {
			byScreen[r.Screen] = append(byScreen[r.Screen], r)
		}
	}
	common := b.everywhere()
	var out []bto.Record
	for _, role := range b.in.App.Roles {
		ways := walk(byScreen, b.screens[shape(b.codePath(b.in.App.Home[role]))], "role:"+role)
		for _, r := range b.records {
			if r.Kind != "element" || !b.doesSomething(ids, r) || !slices.Contains(r.Roles, "role:"+role) ||
				common[r.Submits] {
				continue
			}
			way, ok := ways[r.Screen]
			if !ok {
				continue
			}
			t := taskOf(ids, r, way)
			if i := slices.IndexFunc(out, func(x bto.Record) bool { return x.ID == t.ID }); i >= 0 {
				out[i].Roles = append(out[i].Roles, "role:"+role)
				continue
			}
			t.Role, t.Roles = "role:"+role, []string{"role:" + role}
			out = append(out, t)
		}
	}
	for _, t := range out {
		b.add(t)
	}
}

// search matches the name of a field that only looks for something in the screen.
var search = regexp.MustCompile(`(?i)^(?:q|s|query|keyword)$|search|filter|busca|filtr|sort|order_?by|page`)

// doesSomething reports whether a button sends something that changes the system. When a script sends the form nobody
// knows the request, and then its fields say it: a form where people only search is not a task, and one that asks for a
// password is, even if it seems to send it with a GET.
func (b *builder) doesSomething(ids map[string]bto.Record, r bto.Record) bool {
	to, get := strings.CutPrefix(r.Submits, "GET ")
	if r.Submits != "" && (!get || b.order(to) != "") {
		return true
	}
	writes := false
	for _, id := range r.Fills {
		f := ids[id]
		if f.Type == "password" {
			return true
		}
		writes = writes || f.Type != "search" && !search.MatchString(f.Name)
	}
	return r.Submits == "" && writes
}

// everywhere are the requests that most screens can send, such as the logout: they are not a task.
func (b *builder) everywhere() map[string]bool {
	screens, by := 0, map[string]map[string]bool{}
	for _, r := range b.records {
		if r.Kind == "screen" && r.Status != bto.Code {
			screens++
		}
		if r.Kind == "element" && r.Submits != "" {
			if by[r.Submits] == nil {
				by[r.Submits] = map[string]bool{}
			}
			by[r.Submits][r.Screen] = true
		}
	}
	out := map[string]bool{}
	for k, s := range by {
		out[k] = len(s) > 2 && len(s)*2 > screens
	}
	return out
}

// walk returns the shortest way to every screen that a role can reach, as the elements to press.
func walk(byScreen map[string][]bto.Record, from, role string) map[string][]string {
	ways := map[string][]string{from: {}}
	for todo := []string{from}; len(todo) > 0; todo = todo[1:] {
		for _, e := range byScreen[todo[0]] {
			if e.GoesTo == "" || !slices.Contains(e.Roles, role) {
				continue
			}
			if _, seen := ways[e.GoesTo]; !seen {
				ways[e.GoesTo] = append(slices.Clone(ways[todo[0]]), e.ID)
				todo = append(todo, e.GoesTo)
			}
		}
	}
	return ways
}

func taskOf(ids map[string]bto.Record, button bto.Record, way []string) bto.Record {
	screen := ids[button.Screen]
	t := bto.Record{ID: "task:" + strings.TrimPrefix(button.ID, "element:"), Kind: "task", Status: bto.App,
		Src: button.Src, Checked: "map",
		Title: cmp.Or(screen.Title, screen.Route) + ": " + button.Name}
	for _, id := range way {
		t.Steps = append(t.Steps, bto.Step{On: id})
	}
	if s := ids[button.State]; s.OpenedBy != "" {
		t.Steps = append(t.Steps, bto.Step{On: s.OpenedBy})
	}
	for _, f := range button.Fills {
		t.Steps = append(t.Steps, bto.Step{On: f})
	}
	t.Steps = append(t.Steps, bto.Step{On: button.ID})
	return t
}
