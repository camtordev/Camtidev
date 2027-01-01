// Package brainmap joins what the code says with what the running system shows into one brain.
//
// When the two agree a record has status both; when they contradict each other it has status conflict and keeps the two
// values. Nothing is decided in silence.
package brainmap

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/live"
)

// Input is what a brain is built from. Code or App can be nil, but not the two.
type Input struct {
	Name, Lang string
	Code       *codemap.Map
	App        *live.Result
}

type builder struct {
	in       Input
	records  []bto.Record
	at       map[string]int
	received []codemap.Rule    // received are the rules of the server for the field that is being added.
	screens  map[string]string // screens are the IDs by the shape of the path.
	used     map[string]int
	shown    map[string][]string // shown are the screens that send each request.
}

// Build returns the brain, without the help of any LLM.
func Build(in Input) *bto.Brain {
	b := &builder{in: in, at: map[string]int{}, screens: map[string]string{}, used: map[string]int{},
		shown: map[string][]string{}}
	out := &bto.Brain{Captures: map[string][]byte{}}
	out.Manifest = bto.Manifest{Name: in.Name, Lang: in.Lang, Sources: map[string]bool{"code": in.Code != nil,
		"app": in.App != nil},
		LLM: bto.LLMUse{Level: "none"}}
	if in.App != nil {
		out.Captures = in.App.Captures
		out.Manifest.Missing = append(out.Manifest.Missing, in.App.Notes...)
		if n := len(in.App.Avoided); n > 0 {
			out.Manifest.Missing = append(out.Manifest.Missing, fmt.Sprintf(
				"%d paths were not opened, because the code does not prove that they only show a screen: %s", n,
				strings.Join(in.App.Avoided[:min(5, n)], ", ")))
		}
		for _, r := range in.App.Roles {
			b.add(bto.Record{ID: "role:" + r, Kind: "role", Status: bto.App, Src: []bto.Source{{From: "app"}}, Name: r})
		}
	}
	if in.Code != nil {
		out.Manifest.Stacks = in.Code.Stacks
		out.Manifest.Missing = append(out.Manifest.Missing, in.Code.Missing...)
	}
	out.Manifest.Coverage = b.allScreens()
	b.actions()
	b.tasks()
	out.Records = b.records
	return out
}

func (b *builder) add(r bto.Record) {
	if i, ok := b.at[r.ID]; ok {
		old := &b.records[i]
		old.Src = append(old.Src, r.Src...)
		return
	}
	b.at[r.ID] = len(b.records)
	b.records = append(b.records, r)
}

func screenID(p string) string { return "screen:" + p }

func code(ref string) bto.Source { return bto.Source{From: "code", Ref: ref} }

func status(inCode, inApp bool) bto.Status {
	switch {
	case inCode && inApp:
		return bto.Both
	case inCode:
		return bto.Code
	}
	return bto.App
}

// allScreens adds the screens of the two sources; the ones with the same shape are the same screen.
func (b *builder) allScreens() bto.Coverage {
	var cover bto.Coverage
	routes, pages := map[string]*codemap.Route{}, map[string]*live.Page{}
	var paths []string
	put := func(p string) string {
		s := shape(p)
		if _, ok := b.screens[s]; !ok {
			b.screens[s] = screenID(p)
			paths = append(paths, p)
		}
		return s
	}
	if b.in.Code != nil {
		for i, r := range b.in.Code.Routes {
			if r.Page {
				routes[put(r.Path)] = &b.in.Code.Routes[i]
			}
		}
	}
	if b.in.App != nil {
		seen := make([]string, 0, len(b.in.App.Pages))
		for p := range b.in.App.Pages {
			seen = append(seen, p)
		}
		slices.Sort(seen)
		for _, p := range seen {
			pages[put(b.codePath(p))] = b.in.App.Pages[p]
		}
	}
	for _, p := range paths {
		r, page := routes[shape(p)], pages[shape(p)]
		if page != nil {
			page = sameFields(page, r)
		}
		b.screen(p, r, page)
		cover.Screens++
		switch status(r != nil, page != nil) {
		case bto.Both:
			cover.Both++
		case bto.Code:
			cover.OnlyCode++
		default:
			cover.OnlyApp++
		}
	}
	return cover
}

// codePath finds the route of the code that a visited path belongs to: /users/new is not /users/{id}.
func (b *builder) codePath(p string) string {
	if b.in.Code == nil {
		return p
	}
	best := ""
	for _, r := range b.in.Code.Routes {
		if r.Method == "GET" && fits(r.Path, p) && (best == "" || strings.Count(r.Path, "{") < strings.Count(best,
			"{")) {
			best = r.Path
		}
	}
	return cmp.Or(best, p)
}

func fits(route, p string) bool {
	a, b := strings.Split(route, "/"), strings.Split(p, "/")
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && !strings.Contains(a[i], "{") {
			return false
		}
	}
	return true
}

// shape is a path with every parameter written the same way.
func shape(p string) string {
	parts := strings.Split(p, "/")
	for i, x := range parts {
		if strings.Contains(x, "{") {
			parts[i] = "{}"
		}
	}
	return strings.Join(parts, "/")
}

func (b *builder) screen(p string, r *codemap.Route, page *live.Page) {
	rec := bto.Record{ID: screenID(p), Kind: "screen", Status: status(r != nil, page != nil), Route: p}
	if r != nil {
		rec.Src, rec.Title, rec.Guards = append(rec.Src, code(r.Ref)), r.Title, r.Guards
	}
	if page != nil {
		rec.Src = append(rec.Src, bto.Source{From: "app", Capture: page.Capture})
		rec.Title, rec.Shows, rec.Refuses = cmp.Or(page.Title, rec.Title), page.Shows, page.Refuses
	}
	if b.in.App != nil {
		rec.Access = b.access(p)
	}
	b.add(rec)
	if r != nil {
		for _, f := range r.Forms {
			if f.Method != "GET" {
				key := f.Method + " " + shape(f.Action)
				b.shown[key] = append(b.shown[key], rec.ID)
			}
		}
	}
	if page != nil {
		b.elements(p, page)
	} else {
		b.codeButtons(p, r)
	}
	b.fields(p, r, page)
}

// access says which roles entered: the real answer of the system, not what the code intends.
func (b *builder) access(p string) map[string]string {
	out := map[string]string{}
	for seen, roles := range b.in.App.Access {
		if shape(b.codePath(seen)) != shape(p) {
			continue
		}
		for role, st := range roles {
			switch {
			case st == 0 || (st >= 200 && st < 300):
				out[role] = "yes"
			case st == 302: // It can be a refusal, or a screen that is not for whoever already entered.
				out[role] = "redirected"
			default:
				out[role] = "no"
			}
		}
	}
	return out
}

func (b *builder) elements(p string, page *live.Page) {
	for _, s := range page.States {
		b.add(bto.Record{ID: "state:" + p + "#" + s.Name, Kind: "state", Status: bto.App,
			Src:    []bto.Source{{From: "app", Capture: s.Capture}},
			Screen: screenID(p), Type: s.Kind, Title: s.Title})
	}
	defer b.openers(p, page)
	for _, e := range page.Elements {
		r := bto.Record{ID: b.elementID(p, e.State, e.Role+":"+e.Name), Kind: "element", Status: bto.App,
			Screen: screenID(p), Type: e.Role,
			Name: e.Name, Confirms: e.Confirms, Src: []bto.Source{{From: "app", Capture: e.Capture, Box: e.Box}}}
		if e.State != "" {
			r.State = b.stateID(p, e.State)
		}
		for _, x := range e.Roles {
			r.Roles = append(r.Roles, "role:"+x)
		}
		if id := b.screens[shape(b.codePath(e.GoesTo))]; e.GoesTo != "" && id != "" {
			r.GoesTo = id
		} else if to := b.order(e.GoesTo); to != "" {
			r.Submits = "GET " + to
			b.shown["GET "+shape(to)] = append(b.shown["GET "+shape(to)], screenID(p))
		}
		for _, n := range e.Fills {
			r.Fills = append(r.Fills, "field:"+p+"#"+n)
		}
		if m, to, ok := strings.Cut(e.Submits, " "); ok {
			r.Submits = m + " " + b.writePath(m, to)
			key := m + " " + shape(b.writePath(m, to))
			b.shown[key] = append(b.shown[key], screenID(p))
		}
		b.add(r)
	}
}

// order is the path of the code that a link gives an order to: it shows no screen and changes something, as the links
// that delete a record.
func (b *builder) order(to string) string {
	if to == "" || b.in.Code == nil {
		return ""
	}
	for _, r := range b.in.Code.Routes {
		if !r.Page && len(r.Effects) > 0 && (r.Method == "GET" || r.Method == "") && fits(r.Path, to) {
			return r.Path
		}
	}
	return ""
}

// openers says what opens each state, when that element was kept.
func (b *builder) openers(p string, page *live.Page) {
	for _, s := range page.States {
		if id := b.elementID(p, "", s.OpenedBy); b.has(id) {
			b.records[b.at["state:"+p+"#"+s.Name]].OpenedBy = id
		}
	}
}

func (b *builder) has(id string) bool {
	_, ok := b.at[id]
	return ok
}

// stateID is empty when the state was not kept, as when the name of its button is data.
func (b *builder) stateID(p, name string) string {
	id := "state:" + p + "#" + name
	if _, ok := b.at[id]; !ok {
		return ""
	}
	return id
}

func (b *builder) elementID(p, state, name string) string {
	if state != "" {
		return "element:" + p + "#" + state + "/" + name
	}
	return "element:" + p + "#" + name
}

// writePath finds the route of the code that receives a request that a form sends.
func (b *builder) writePath(method, p string) string {
	if b.in.Code != nil {
		for _, r := range b.in.Code.Routes {
			if r.Method == method && fits(r.Path, p) {
				return r.Path
			}
		}
	}
	return p
}

// codeButtons adds the links and the button of each form of a screen that nobody could visit.
func (b *builder) codeButtons(p string, r *codemap.Route) {
	for _, l := range r.Links {
		b.add(bto.Record{ID: b.elementID(p, "", "link:"+l.Name), Kind: "element", Status: bto.Code,
			Screen: screenID(p), Type: "link",
			Name: l.Name, GoesTo: b.screens[shape(l.To)], Src: []bto.Source{code(l.Ref)}})
	}
	for _, f := range r.Forms {
		if f.Submit == "" {
			continue
		}
		rec := bto.Record{ID: b.elementID(p, "", "button:"+f.Submit), Kind: "element", Status: bto.Code,
			Screen: screenID(p), Type: "button",
			Name: f.Submit, Src: []bto.Source{code(f.Ref)}}
		if f.Method != "" { // Without it, a script sends the form and the code does not say where.
			rec.Submits = f.Method + " " + f.Action
		}
		for _, x := range f.Fields {
			if slices.ContainsFunc(r.Fields, func(y codemap.Field) bool { return y.Name == x.Name }) {
				rec.Fills = append(rec.Fills, "field:"+p+"#"+x.Name)
			}
		}
		b.add(rec)
	}
}

// actions adds what the server does, with the screens from where it is asked.
func (b *builder) actions() {
	if b.in.Code == nil {
		return
	}
	for _, r := range b.in.Code.Routes {
		if r.Page {
			continue
		}
		screens := b.shown[r.Method+" "+shape(r.Path)]
		slices.Sort(screens)
		rec := bto.Record{ID: "action:" + r.Method + " " + r.Path, Kind: "action", Status: bto.Code,
			Src: []bto.Source{code(r.Ref)}, Method: r.Method,
			Route: r.Path, Guards: r.Guards, Codes: r.Codes, Then: r.Then, Uses: r.Effects,
			ShownIn: slices.Compact(screens)}
		if len(r.Handler) > 0 {
			rec.Name = r.Handler
		}
		b.add(rec)
	}
}

// Functions returns the code of the function of each action that changes something, by the ID of its record.
func Functions(m *codemap.Map) map[string]string {
	out := map[string]string{}
	for _, r := range m.Routes {
		if !r.Page && r.Method != "GET" {
			out["action:"+r.Method+" "+r.Path] = r.Body()
		}
	}
	return out
}

func number(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}
