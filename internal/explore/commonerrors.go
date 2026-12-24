package explore

import (
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// CommonError is a JavaScript error that most pages throw: a defect of their shared layout, reported once for the
// application (D-19).
type CommonError struct {
	Detail string `json:"detail"`
	// Routes is how many of the Pages shown threw it.
	Routes int `json:"routes"`
	Pages  int `json:"pages"`
	// Evidence is the state of the first page that threw it.
	Evidence []string `json:"evidence,omitempty"`
}

// minCommonPages is how many pages an application must have shown before "most of them" means anything.
const minCommonPages = 5

// settleCommonErrors takes the errors of the shared layout out of the screens and the actions, and reports each one
// once. An error that is on most pages does not tell a broken screen from a good one, and marking all of them hid the
// whole application from its replica (urlhub).
func (r *run) settleCommonErrors() {
	r.report.CommonErrors = r.commonErrors()
	if len(r.report.CommonErrors) == 0 {
		return
	}
	for _, scr := range r.rec.screens {
		scr.problems = slices.DeleteFunc(scr.problems, r.isCommon)
	}
	r.rec.claims = slices.DeleteFunc(r.rec.claims, func(c model.Claim) bool {
		problems := r.failed[c.Subject]
		return c.Predicate == "tech_status" && len(problems) > 0 &&
			!slices.ContainsFunc(problems, func(p Problem) bool { return !r.isCommon(p) })
	})
}

func (r *run) isCommon(p Problem) bool {
	return p.Kind == ProblemJSError && slices.ContainsFunc(r.report.CommonErrors, func(e CommonError) bool {
		return e.Detail == p.Detail
	})
}

func (r *run) commonErrors() []CommonError {
	pages, seen := 0, map[string]*CommonError{}
	for _, route := range sortedKeys(r.rec.screens) {
		scr := r.rec.screens[route]
		if len(scr.states) == 0 {
			continue
		}
		pages++
		counted := map[string]bool{}
		for _, p := range scr.problems {
			if p.Kind != ProblemJSError || counted[p.Detail] {
				continue
			}
			counted[p.Detail] = true
			if seen[p.Detail] == nil {
				seen[p.Detail] = &CommonError{Detail: p.Detail, Evidence: p.Evidence}
			}
			seen[p.Detail].Routes++
		}
	}
	var out []CommonError
	for _, detail := range sortedKeys(seen) {
		if e := seen[detail]; pages >= minCommonPages && e.Routes*2 > pages {
			e.Pages = pages
			out = append(out, *e)
		}
	}
	return out
}

// actionFailed marks an action with the technical failures of the page that it led to.
func (r *run) actionFailed(action string, page Page, evidence ...model.Evidence) {
	problems := page.problems()
	if len(problems) == 0 {
		return
	}
	r.failed[action] = append(r.failed[action], problems...)
	r.rec.claim(action, "tech_status", string(model.TechError), evidence...)
}
