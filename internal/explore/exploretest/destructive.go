package exploretest

import (
	"context"
	"maps"
	"slices"

	"github.com/camtordev/bunji/internal/explore"
)

// Confirm clicks selector accepting the dialog it opens (HU-EXP-04).
func (t *tab) Confirm(_ context.Context, selector string) (explore.Page, error) {
	return t.click(selector, true), nil
}

// SetPage replaces the page at path, as a change of the data of the site would.
func (s *Site) SetPage(path string, p SitePage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Pages[path] = p
}

// Events returns the clicks, confirmations and database resets, in order.
func (s *Site) Events() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

// Resetter is an explore.Resetter over a Site: Reset puts back the pages the site had when the
// resetter was made, as a reset of the database to the template data would.
type Resetter struct {
	site     *Site
	template map[string]SitePage
	// Fail, when set, is the error of every Reset.
	Fail error
}

var _ explore.Resetter = (*Resetter)(nil)

// NewResetter keeps the pages of site as the template.
func NewResetter(site *Site) *Resetter {
	site.mu.Lock()
	defer site.mu.Unlock()
	return &Resetter{site: site, template: maps.Clone(site.Pages)}
}

// Reset records the reset and restores the template pages.
func (r *Resetter) Reset(context.Context) error {
	if r.Fail != nil {
		return r.Fail
	}
	r.site.mu.Lock()
	defer r.site.mu.Unlock()
	r.site.events = append(r.site.events, "reset")
	r.site.Pages = maps.Clone(r.template)
	return nil
}
