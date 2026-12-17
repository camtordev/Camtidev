package exploretest

import (
	"context"
	"fmt"
	"slices"

	"github.com/camtordev/bunji/internal/explore"
)

// Form is how a Site answers the submission of a form: Validate returns the error messages by
// field selector, and an answer without messages accepts the form and leads to Next.
type Form struct {
	// Validate checks the values by field selector; nil accepts every submission.
	Validate func(values map[string]string) map[string]string
	// Next is the path shown after an accepted submission.
	Next string
}

// Probe is one form submission made by explore.Tab.Probe.
type Probe struct {
	Path   string
	Fills  []explore.Fill
	Submit string
}

// Probes returns the probes received, in order.
func (s *Site) Probes() []Probe {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.probes)
}

// Probe submits the form of submit on the current page. A rejected submission answers 422 with the
// page as it is and the messages on its fields; an accepted one redirects to the Next page.
func (t *tab) Probe(_ context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	s := t.site
	s.mu.Lock()
	s.probes = append(s.probes, Probe{Path: t.path, Fills: slices.Clone(fills), Submit: submit})
	sp := s.Pages[t.path]
	f, ok := sp.Forms[submit]
	s.mu.Unlock()
	if !ok {
		return explore.Page{}, fmt.Errorf("exploretest: no form %s on %s", submit, t.path)
	}
	values := map[string]string{}
	for _, fl := range fills {
		values[fl.Selector] = fl.Value
	}
	var errs map[string]string
	if f.Validate != nil {
		errs = f.Validate(values)
	}
	post := explore.Request{Method: "POST", URL: s.Base + t.path, Type: "Document", Status: 302}
	if len(errs) == 0 {
		return t.at(s.serve(t.role, f.Next, &post)), nil
	}
	post.Status = 422
	page := sp.Page
	page.Elements = slices.Clone(page.Elements)
	for i, e := range page.Elements {
		page.Elements[i].Message = errs[e.Selector]
	}
	page.Requests = []explore.Request{post}
	page.Status = 422
	p := s.page(page, t.path, nil)
	return p, nil
}
