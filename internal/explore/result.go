package explore

import "slices"

// result classifies the routes, computes the coverage and builds the model input.
func (r *run) result() *Result {
	r.settleCommonErrors()
	r.settleRoleFailures()
	r.report.Routes = r.routeReports()
	r.report.Coverage = r.coverage()
	r.report.States = len(r.rec.states)
	login := ""
	if r.loginPath != "" {
		login = r.data.pattern(r.loginPath)
	}
	r.rec.finishTransitions(login)
	r.rec.finishScreens(r.report.Routes)
	names := make([]string, len(r.roles))
	for i, role := range r.roles {
		names[i] = role.Name
	}
	if r.rec.sawGuestPage() && !slices.Contains(names, AnonymousRole) {
		names = append(names, AnonymousRole)
	}
	return &Result{Model: r.rec.input(r.in.AnalysisKey, names), Report: r.report,
		Screenshots: r.rec.screenshots, Network: r.rec.network}
}

// routeReports classifies every known route (CA-EXP-05): with errors when a role saw a technical
// failure, unreachable when it is declared and no link reaches it, functional otherwise.
func (r *run) routeReports() []RouteReport {
	out := make([]RouteReport, 0, len(r.known))
	for _, route := range sortedKeys(r.known) {
		k := r.known[route]
		rr := RouteReport{Route: route, Sample: k.sample, Declared: k.declared, Linked: k.linked,
			Access: map[string]Access{}, Status: StatusFunctional}
		if scr, ok := r.rec.screens[route]; ok {
			for role, a := range scr.access {
				rr.Access[role] = a
			}
			rr.Problems, rr.RoleProblems = scr.problems, scr.roleProblems
			rr.LoginRequired = scr.asksLogin || scr.access[AnonymousRole] == AccessDenied && scr.allowed()
			rr.External = slices.Sorted(slices.Values(scr.external))
		}
		switch {
		case len(rr.Problems) > 0:
			rr.Status = StatusError
		case k.declared && !k.linked:
			rr.Status = StatusUnreachable
		}
		out = append(out, rr)
	}
	return out
}

// coverage is, per role, the known routes it visited over the known routes (CA-EXP-01.3).
func (r *run) coverage() []Coverage {
	out := make([]Coverage, 0, len(r.roles))
	for _, role := range r.roles {
		c := Coverage{Role: role.Name, Known: len(r.known)}
		for route := range r.known {
			if r.visited[role.Name][route] {
				c.Reached++
			}
		}
		c.Percent = 100
		if c.Known > 0 {
			c.Percent = c.Reached * 100 / c.Known
		}
		out = append(out, c)
	}
	return out
}
