package explore

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

// destructiveWords are the names of actions that delete or void data (HU-EXP-04), also in Portuguese, French, German,
// Italian, Indonesian, Dutch, Polish and Russian.
const destructiveWords = `eliminar|borrar|anular|quitar|delete|remove|destroy|excluir|apagar|deletar|supprimer|` +
	`löschen|loeschen|elimina|cancella|hapus|verwijder|usu[nń]|удалить`

// destructiveName matches the accessible name of an action that deletes or voids data.
var destructiveName = regexp.MustCompile(`(?i)` + destructiveWords)

// recorder turns what the browser saw into the entities and claims of the model.
type recorder struct {
	base *url.URL
	// data are the path segments known to be data (datasegments.go).
	data dataValues
	// noCredentials are the roles without a user in config.yml.
	noCredentials map[string]bool
	roles         map[string]string // role name -> role ID
	screens       map[string]*screenAcc
	states        map[string]model.State
	elements      map[string]model.Element
	fields        map[string]model.Field
	// sentNames are the names that the requests gave to fields without one, by the ID of the field (sentnames.go).
	sentNames   map[string]string
	actions     map[string]model.Action
	transitions map[string]model.Transition
	edges       []edge
	firstState  map[[2]string]string // role, route -> first state ID
	claims      []model.Claim
	screenshots map[string][]byte
	network     map[string]NetworkRecord
	// calls are the answers that the scripts of the pages got, by role and route (calls.go).
	calls map[[2]string]calls
	// headerSession are the roles whose scripts send the session in a header.
	headerSession map[string]bool
	// browserSession says that the browser carries a session by itself, such as a cookie: a page that a role opened
	// refused a visitor.
	browserSession bool
	// signedIn reports whether the session of a role is open.
	signedIn func(role string) bool
}

// screenAcc gathers what the visits of every role said about one route.
type screenAcc struct {
	id, route, title string
	public           bool
	access           map[string]Access
	accessEvidence   map[string]model.Evidence
	// refusal is the status with which the server refused each role at the address; called are the roles whose access
	// comes from the calls of their pages; unsettled says that some refusal proved nothing (calls.go).
	refusal map[string]int
	// sentAway are the roles that the server sent to another page (newaccount.go).
	sentAway  map[string]bool
	called    map[string]bool
	unsettled bool
	states    []string
	problems  []Problem
	// roleProblems are the ones of a screen that works for some role (rolefailures.go).
	roleProblems []Problem
	// external are the public hosts whose requests failed on the screen (D-17).
	external []string
	content  []string
	// asksLogin says that a visitor without a session was sent away.
	asksLogin bool
}

// edge is a link followed by a role, resolved to a transition when its target was recorded.
type edge struct {
	role, from, action, route string
}

func newRecorder(base *url.URL) *recorder {
	return &recorder{base: base, roles: map[string]string{}, screens: map[string]*screenAcc{},
		states: map[string]model.State{}, elements: map[string]model.Element{}, fields: map[string]model.Field{},
		sentNames: map[string]string{},
		actions:   map[string]model.Action{}, transitions: map[string]model.Transition{},
		firstState: map[[2]string]string{}, screenshots: map[string][]byte{}, network: map[string]NetworkRecord{},
		calls: map[[2]string]calls{}, headerSession: map[string]bool{}, signedIn: func(string) bool { return true }}
}

func (r *recorder) screen(route string) *screenAcc {
	s, ok := r.screens[route]
	if !ok {
		s = &screenAcc{id: model.ScreenID(route, "GET"), route: route, access: map[string]Access{},
			accessEvidence: map[string]model.Evidence{}, refusal: map[string]int{}, sentAway: map[string]bool{},
			called: map[string]bool{}}
		r.screens[route] = s
	}
	return s
}

// linkAction is a link of a recorded state with the action that follows it.
type linkAction struct {
	action string
	target target
}

// clickAction is an element of a recorded state that may open another state, with its action.
type clickAction struct {
	action  string
	element Element
}

// state records a page that answered for role at route: its state, screenshot, elements, fields
// and actions. It returns the state ID, the links of the page and the elements to click.
func (r *recorder) state(role, route string, p Page) (string, []linkAction, []clickAction) {
	scr := r.screen(route)
	if scr.title == "" {
		scr.title = p.Title
	}
	id, _ := r.addState(scr, model.StatePage, p.Fingerprint, p)
	key := [2]string{role, route}
	if _, ok := r.firstState[key]; !ok {
		r.firstState[key] = id
	}
	r.claim(id, "observed_by:"+role, "true", screenshotEvidence(id))
	links, clicks := r.elementsOf(id, scr, p.Elements)
	return id, links, clicks
}

// addState records a state of scr with its screenshot and reports whether it is new.
func (r *recorder) addState(scr *screenAcc, kind model.StateKind, fp string, p Page) (string, bool) {
	if fp == "" { // the browser could not read the page: one that did not answer has no structure to tell it by
		fp = sha256Hex([]byte("no answer"))
	}
	id := model.StateID(scr.id, kind, fp)
	if _, ok := r.states[id]; ok {
		return id, false
	}
	shot := screenshotEvidence(id)
	r.states[id] = model.State{ID: id, Screen: scr.id, Kind: kind, Fingerprint: fp, Name: p.Title,
		Screenshot: shot.ID}
	r.screenshots[id] = p.shot()
	scr.states = append(scr.states, id)
	return id, true
}

// shot returns the screenshot of the page.
func (p Page) shot() []byte {
	if p.Screenshot == nil && p.Capture != nil {
		return p.Capture()
	}
	return p.Screenshot
}

// elementsOf records the elements of a state; the ordinal tells apart equal role and name pairs.
// It returns the links and the elements that may open another state of the page.
func (r *recorder) elementsOf(state string, scr *screenAcc, elements []Element) ([]linkAction, []clickAction) {
	ordinals := map[[2]string]int{}
	var links []linkAction
	var clicks []clickAction
	for _, e := range elements {
		k := [2]string{e.Role, e.Name}
		ord := ordinals[k]
		ordinals[k] = ord + 1
		id := model.ElementID(state, e.Role, e.Name, ord)
		if _, ok := r.elements[id]; !ok {
			r.elements[id] = model.Element{ID: id, State: state, Kind: kindOf(e), AccessibleRole: e.Role,
				AccessibleName: e.Name, Ordinal: ord, Label: e.Label, Locators: locators(e), Box: boxOf(e.Box)}
		}
		act := r.action(id, e)
		if e.isControl() && e.Field != "" {
			r.field(scr, state, id, e)
		}
		href := e.Href
		if to := opens(elements, e); to != "" {
			href = to
		}
		if _, deletes := r.deletingLink(e); deletes {
			continue // it runs with the destructive actions, between two resets
		}
		if t, ok := r.data.linkTarget(r.base, href); ok && (e.isLink() || href != e.Href) {
			if r.actions[act].Destructive {
				t.query = "" // opening it with its record would delete it
			}
			links = append(links, linkAction{action: act, target: t})
		}
		if e.isClickable() && !r.actions[act].Destructive {
			clicks = append(clicks, clickAction{action: act, element: e})
		}
	}
	return links, clicks
}

// deletingLink returns where a link of the system goes when opening its address deletes a record, whatever the link is
// called, such as an icon to /items/5/delete. A link that asks whether one is sure is one too, in any language
// (cbt-flask deletes with "hapus").
func (r *recorder) deletingLink(e Element) (target, bool) {
	t, ok := r.data.linkTarget(r.base, e.Href)
	u, err := r.base.Parse(e.Href)
	if !ok || err != nil || !e.isLink() || logoutName.MatchString(e.Name) ||
		!e.Confirms && !deletingAddress.MatchString(t.path) && !deletingAddress.MatchString(u.RawQuery) {
		return target{}, false
	}
	t.query = u.RawQuery
	return t, true
}

func (r *recorder) action(element string, e Element) string {
	kind := model.ActionClick
	switch {
	case e.isLink():
		kind = model.ActionNavigate
	case e.isSubmit():
		kind = model.ActionSubmit
	case e.Tag == "select":
		kind = model.ActionSelect
	case e.isControl():
		kind = model.ActionType
	}
	id := model.ActionID(element, kind)
	if _, ok := r.actions[id]; !ok {
		_, deletes := r.deletingLink(e)
		destructive := kind != model.ActionType && destructiveName.MatchString(e.Name) || deletes
		r.actions[id] = model.Action{ID: id, Element: element, Kind: kind, Destructive: destructive,
			TechStatus: model.TechOK}
	}
	return id
}

// field records a form control as a field of the screen, with the rules its attributes declare.
func (r *recorder) field(scr *screenAcc, state, element string, e Element) {
	id := model.FieldID(scr.id, e.Field)
	shot := screenshotEvidence(state)
	if _, ok := r.fields[id]; !ok {
		r.fields[id] = model.Field{ID: id, Screen: scr.id, Name: e.Field, Element: element}
		if len(e.Options) > 0 {
			var texts []string
			for _, o := range e.Options {
				texts = append(texts, strings.ReplaceAll(o, ",", ";")) // the claim separates them by commas
			}
			r.claim(id, "options", strings.Join(texts, ","), shot)
		}
	}
	dataType := e.Type
	if dataType == "" {
		dataType = e.Tag
	}
	r.claim(id, "type", dataType, shot)
	r.claim(id, "required", strconv.FormatBool(e.Required), shot)
	if e.Required {
		r.claim(id, "rule:"+string(model.RuleRequired), "", shot)
	}
	if e.Tag == "input" && e.Type == "email" {
		r.claim(id, "rule:"+string(model.RuleEmail), "", shot)
	}
	for _, rp := range attributeRules(e) {
		r.claim(id, "rule:"+string(rp.kind), rp.param, shot)
	}
	if method, address, ok := strings.Cut(e.Sends, " "); ok && strings.HasPrefix(r.relative(address), "/") {
		r.claim(id, analysis.PredicateSends, method+" "+r.data.pattern(pathOf(r.relative(address))), shot)
	}
	if e.Component != "" {
		r.claim(id, analysis.PredicateComponent, e.Component, shot)
	}
}

// requests saves the requests of one action of role as network evidence and returns their IDs.
// The ID and the record depend only on the role, the action and the request, never on the browser
// request IDs, so two runs give the same evidence. The same visit can answer something else later, such as the home
// page after the login: then both answers are kept, each with its ID.
func (r *recorder) requests(role, actionKey string, reqs []Request) []model.Evidence {
	out := make([]model.Evidence, 0, len(reqs))
	for i, call := range reqs {
		q := call
		q.URL, q.SendsSession, q.Body, q.Refused = r.relative(q.URL), false, nil, nil
		key := []string{role, actionKey, strconv.Itoa(i), q.Method, q.URL}
		rec := NetworkRecord{Role: role, Action: actionKey, Request: q}
		for {
			sum := sha256.Sum256([]byte(strings.Join(key, "\x1f")))
			rec.ID = "req-" + hex.EncodeToString(sum[:])[:12]
			if old, ok := r.network[rec.ID]; !ok || old == rec {
				break
			}
			key = append(key, "again")
		}
		r.network[rec.ID] = rec
		ev := r.networkEvidence(rec.ID)
		r.noteCall(role, call, ev)
		out = append(out, ev)
	}
	return out
}

// relative returns the path and query of a URL of the system, or the URL itself for other hosts.
func (r *recorder) relative(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host != r.base.Host {
		return raw
	}
	u.Scheme, u.Host, u.User, u.Fragment = "", "", nil, ""
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String()
}

// networkEvidence is the evidence of a saved request, with the hash of its file.
func (r *recorder) networkEvidence(id string) model.Evidence {
	data, err := EncodeRecord(r.network[id])
	ev := model.Evidence{Kind: model.EvidenceNetwork, Ref: id}
	if err == nil {
		ev.Hash = sha256Hex(data)
	}
	return ev
}

// sha256Hex returns "sha256:<hex>" of data, the hash form of the model.
func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (r *recorder) claim(subject, predicate, value string, evidence ...model.Evidence) {
	if len(evidence) == 0 {
		return
	}
	r.claims = append(r.claims, model.Claim{Subject: subject, Predicate: predicate, Value: value,
		Origin: model.OriginSandbox, Evidence: evidence})
}

func screenshotEvidence(state string) model.Evidence {
	return model.Evidence{ID: model.EvidenceID(model.EvidenceScreenshot, state), Kind: model.EvidenceScreenshot,
		Ref: state}
}

func kindOf(e Element) string {
	if e.Tag == "" {
		return e.Role
	}
	return e.Tag
}

// locators lists the ways to find an element, by priority: role and name, label, CSS selector.
func locators(e Element) []model.Locator {
	out := []model.Locator{{Strategy: "role", Value: e.Role + " " + strconv.Quote(e.Name), Priority: 0}}
	if e.Label != "" {
		out = append(out, model.Locator{Strategy: "label", Value: e.Label, Priority: 1})
	}
	return append(out, model.Locator{Strategy: "css", Value: e.Selector, Priority: 2})
}

func boxOf(b *Box) *model.Box {
	if b == nil {
		return nil
	}
	return &model.Box{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
}

func sortedKeys[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
