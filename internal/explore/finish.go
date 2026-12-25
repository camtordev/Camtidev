package explore

import (
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// access records the access of role to a route, with the evidence of the visit.
func (r *recorder) access(role, route string, a Access, ev model.Evidence) {
	scr := r.screen(route)
	if _, ok := scr.access[role]; ok {
		return
	}
	scr.access[role] = a
	scr.accessEvidence[role] = ev
}

// finishTransitions turns each followed link into a transition when the role reached its target. login is the route of
// the login.
func (r *recorder) finishTransitions(login string) {
	for _, e := range r.edges {
		to, ok := r.firstState[[2]string{e.role, e.route}]
		if !ok {
			e.role, to, ok = r.visitorStep(e, login)
		}
		if !ok {
			continue
		}
		t := model.Transition{From: e.from, Action: e.action, To: to, Role: r.roles[e.role],
			Result: model.ResultSuccess}
		t.ID = model.TransitionID(t.From, t.Action, t.To, t.Role)
		r.transitions[t.ID] = t
	}
}

// visitorStep returns the role and the target of a link between the login and the pages for who has no session. Whoever
// reads the login has none yet, although a role of the system opened it: the way to sign up, or to recover the
// password, is of the visitor, and so is the way back.
func (r *recorder) visitorStep(e edge, login string) (role, to string, ok bool) {
	scr := r.screens[login]
	if scr == nil {
		return e.role, "", false
	}
	if slices.Contains(scr.states, e.from) {
		to, ok = r.firstState[[2]string{AnonymousRole, e.route}]
		return AnonymousRole, to, ok
	}
	if e.role == AnonymousRole && e.route == login {
		return AnonymousRole, scr.states[0], len(scr.states) > 0
	}
	return e.role, "", false
}

// finishScreens adds the claims of every screen: roles with access, technical status, route
// status, per-role access, problems and content.
func (r *recorder) finishScreens(routes []RouteReport) {
	byRoute := map[string]RouteReport{}
	for _, rr := range routes {
		byRoute[rr.Route] = rr
	}
	for _, route := range sortedKeys(r.screens) {
		scr := r.screens[route]
		ev := r.screenEvidence(scr)
		if ev == nil {
			continue
		}
		r.claim(scr.id, "title", scr.title, *ev)
		if !scr.unsettled { // the list would say that a role it lacks has no access
			r.claim(scr.id, "roles", r.allowedRoles(scr), *ev)
		}
		tech := model.TechOK
		if len(scr.problems) > 0 {
			tech = model.TechError
		}
		r.claim(scr.id, "tech_status", string(tech), *ev)
		if rr, ok := byRoute[route]; ok {
			r.claim(scr.id, "explore_status", string(rr.Status), *ev)
		}
		for _, role := range sortedKeys(scr.access) {
			r.claim(scr.id, "access:"+role, string(scr.access[role]), scr.accessEvidence[role])
		}
		r.problemClaims(scr)
		for i, text := range scr.content {
			r.claim(scr.id, "content:instruction:"+strconv.Itoa(i), text, *ev)
		}
	}
}

// screenEvidence is the screenshot of the first state of a screen, or the main request of its
// first visit when no state was recorded.
func (r *recorder) screenEvidence(scr *screenAcc) *model.Evidence {
	if len(scr.states) > 0 {
		ev := screenshotEvidence(scr.states[0])
		return &ev
	}
	for _, role := range sortedKeys(scr.accessEvidence) {
		ev := scr.accessEvidence[role]
		return &ev
	}
	return nil
}

// allowedRoles lists the role IDs with access; a public screen, seen before the login, has none.
func (r *recorder) allowedRoles(scr *screenAcc) string {
	if scr.public {
		return ""
	}
	var ids []string
	for role, a := range scr.access {
		if a == AccessAllowed && r.roles[role] != "" {
			ids = append(ids, r.roles[role])
		}
	}
	slices.Sort(ids)
	return strings.Join(ids, ",")
}

// problemClaims adds one claim per kind of problem, with the details joined and every evidence.
func (r *recorder) problemClaims(scr *screenAcc) {
	byKind := map[string][]Problem{}
	for _, p := range scr.problems {
		byKind[string(p.Kind)] = append(byKind[string(p.Kind)], p)
	}
	for _, kind := range sortedKeys(byKind) {
		var details []string
		var evidence []model.Evidence
		for _, p := range byKind[kind] {
			if p.Detail != "" && !slices.Contains(details, p.Detail) {
				details = append(details, p.Detail)
			}
			for _, id := range p.Evidence {
				evidence = append(evidence, r.evidenceOf(id))
			}
		}
		r.claim(scr.id, "error:"+kind, strings.Join(details, "; "), evidence...)
	}
}

// evidenceOf maps an evidence ID of a Problem to the model evidence: a state ID is a screenshot,
// anything else a request.
func (r *recorder) evidenceOf(id string) model.Evidence {
	if strings.HasPrefix(id, model.PrefixState) {
		return screenshotEvidence(id)
	}
	return r.networkEvidence(id)
}

// input returns the entities and claims for the model Builder.
func (r *recorder) input(key string, roleNames []string) model.Input {
	r.renameFields()
	m := model.Model{}
	for _, name := range roleNames {
		ref := name
		if name == AnonymousRole || r.noCredentials[name] {
			ref = ""
		}
		m.Roles = append(m.Roles, model.Role{ID: r.roles[name], Name: name, CredentialsRef: ref})
	}
	for _, route := range sortedKeys(r.screens) {
		scr := r.screens[route]
		if r.screenEvidence(scr) == nil {
			continue
		}
		m.Screens = append(m.Screens, model.Screen{ID: scr.id, Route: route, Method: "GET", Title: scr.title,
			TechStatus: model.TechOK, Visibility: model.VisibilityVisible})
	}
	for _, id := range sortedKeys(r.states) {
		m.States = append(m.States, r.states[id])
	}
	for _, id := range sortedKeys(r.elements) {
		m.Elements = append(m.Elements, r.elements[id])
	}
	for _, id := range sortedKeys(r.fields) {
		m.Fields = append(m.Fields, r.fields[id])
	}
	for _, id := range sortedKeys(r.actions) {
		m.Actions = append(m.Actions, r.actions[id])
	}
	for _, id := range sortedKeys(r.transitions) {
		m.Transitions = append(m.Transitions, r.transitions[id])
	}
	return model.Input{AnalysisKey: key, Entities: m, Claims: r.claims}
}
