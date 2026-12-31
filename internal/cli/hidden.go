package cli

import (
	"regexp"
	"slices"

	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/review"
)

// hider knows what the dev does not want in the brain: the exclude_paths of config.yml and the screens that the
// review hid.
type hider struct {
	exclude []string
	// decisions is the path of review.yml; empty means none.
	decisions string
}

var routeParam = regexp.MustCompile(`\{[^/}]*\}`)

// private returns what says whether a path is hidden.
func (h hider) private() (func(string) bool, error) {
	d := review.New()
	if h.decisions != "" {
		var err error
		if d, err = review.Load(h.decisions); err != nil {
			return nil, err
		}
	}
	return func(p string) bool {
		if explore.Excluded(h.exclude, p) {
			return true
		}
		for _, route := range []string{p, routeParam.ReplaceAllString(p, "{id}")} {
			if d.Screens[model.ScreenID(route, "GET")].Visibility == model.VisibilityHidden {
				return true
			}
		}
		return false
	}, nil
}

// hide takes out of the map the hidden paths, and what leads to them.
func (h hider) hide(m *codemap.Map) error {
	private, err := h.private()
	if err != nil {
		return err
	}
	m.Routes = slices.DeleteFunc(m.Routes, func(r codemap.Route) bool { return private(r.Path) })
	for i := range m.Routes {
		r := &m.Routes[i]
		r.Links = slices.DeleteFunc(r.Links, func(l codemap.Link) bool { return private(l.To) })
		r.Forms = slices.DeleteFunc(r.Forms, func(f codemap.Form) bool { return private(f.Action) })
		r.Then = slices.DeleteFunc(r.Then, private)
	}
	return nil
}

// hideSeen does the same with what was seen in the running system.
func (h hider) hideSeen(res *live.Result) error {
	private, err := h.private()
	if err != nil {
		return err
	}
	for p, page := range res.Pages {
		if private(p) {
			delete(res.Pages, p)
			delete(res.Captures, page.Capture)
			for _, s := range page.States {
				delete(res.Captures, s.Capture)
			}
			continue
		}
		page.Elements = slices.DeleteFunc(page.Elements, func(e live.Element) bool {
			return e.GoesTo != "" && private(e.GoesTo)
		})
	}
	for p := range res.Access {
		if private(p) {
			delete(res.Access, p)
		}
	}
	res.Avoided = slices.DeleteFunc(res.Avoided, private)
	return nil
}
