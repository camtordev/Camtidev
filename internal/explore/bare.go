package explore

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// An address that the code declares says nothing of the parameters that it needs: "/article/search" alone fails, and
// the search box of the layout works. So a declared route that fails when it is opened by itself is not judged yet: it
// waits until the links and the forms of the system have shown how it is used, and is judged by that (CA-EXP-05.1).

// holds opens a route that nothing in the interface has led to and reports whether it waits, because it failed without
// parameters. The page is returned, so it is not loaded twice.
func (r *run) holds(ctx context.Context, tab Tab, role, route string) (Page, bool, error) {
	k := r.known[route]
	if r.settled || k.linked || !k.declared || strings.Contains(k.sample, "?") {
		return Page{}, false, nil
	}
	page, err := r.open(ctx, tab, r.base.String()+k.sample)
	if err != nil {
		return Page{}, false, fmt.Errorf("%w: visit %s: %w", ErrBrowser, k.sample, err)
	}
	needsMore := page.Status >= http.StatusInternalServerError || page.Status == http.StatusBadRequest ||
		page.Status == http.StatusUnprocessableEntity
	if !needsMore {
		return page, false, nil
	}
	r.report.Visits++
	r.visited[role][route] = true
	r.held = append(r.held, heldVisit{role: role, route: route})
	return page, true, nil
}

// heldVisit is a route that waits to be judged for a role.
type heldVisit struct{ role, route string }

// settle opens again the routes that waited, now with what the exploration learned of them. One that nobody used has
// its failure recorded.
func (r *run) settle(ctx context.Context) error {
	r.settled = true
	for _, h := range r.held {
		r.visited[h.role][h.route] = false
	}
	r.held = nil
	return r.phases(ctx)
}

// learnUse keeps how a submission used a route: the address with its parameters.
func (r *run) learnUse(route string, after Page) {
	k, ok := r.known[route]
	if !ok {
		return
	}
	k.linked = true
	if used := r.rec.relative(after.URL); strings.Contains(used, "?") && strings.HasPrefix(used, "/") &&
		!strings.Contains(k.sample, "?") && after.Status < http.StatusBadRequest && !answersPost(after) {
		k.sample = used
	}
}
