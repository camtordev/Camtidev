package exploretest

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/camtordev/bunji/internal/explore"
)

// User is a user of a Site.
type User struct {
	Password string
	Role     string
}

// SitePage is one recorded page of a Site.
type SitePage struct {
	// Public pages answer without a login.
	Public bool
	// Roles limits the page to these roles; empty means any logged-in user. Others get 403.
	Roles []string
	// Page is what the browser sees. URL is set by the site; a zero Status means 200, and a page
	// without requests gets one for its main document.
	Page explore.Page
	// Clicks are what a click on an element of the page does, by selector. A selector without an
	// entry leaves the page as it is.
	Clicks map[string]Click
	// Forms are what the site does with a probe of a form of the page, by the selector of its
	// submit button. A probe of a form without an entry fails.
	Forms map[string]Form
}

// Click is the result of clicking an element: another state of the same page, or a navigation.
type Click struct {
	// Page is the page after the click, on the same address; its requests are only those it lists.
	Page explore.Page
	// Path, when set, navigates to that page of the site instead.
	Path string
	// SignIn opens the session of this role, such as a login provider that sends the browser back.
	SignIn string
	// Dialog makes the element ask with a JavaScript confirm() first: Click dismisses it and leaves
	// the page as it is; Confirm accepts it and does the click (HU-EXP-04).
	Dialog bool
	// Do runs when the click happens, after the dialog if any, such as deleting a row of the site.
	Do func(*Site)
}

// Submission is one form submission received by a Site.
type Submission struct {
	Fills  []explore.Fill
	Submit string
}

// Site is a recorded web application served by a fake browser: it implements explore.Browser.
// "/" redirects to the login page or, after a login, to the landing page.
type Site struct {
	Base      string
	LoginPath string
	Landing   string
	// Home, when set, is the public page "/" shows before a login instead of the login form.
	Home  string
	Users map[string]User
	Pages map[string]SitePage

	mu          sync.Mutex
	visits      map[string]int
	submissions []Submission
	probes      []Probe
	clicks      []string
	events      []string
	tabs        int
}

var _ explore.Browser = (*Site)(nil)

// Open returns a tab with its own session.
func (s *Site) Open(context.Context) (explore.Tab, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tabs++
	return &tab{site: s}, nil
}

// Visits returns how many times path was loaded.
func (s *Site) Visits(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.visits[path]
}

// Submissions returns the form submissions received, in order.
func (s *Site) Submissions() []Submission {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.submissions)
}

// Clicks returns the selectors clicked, in order, each with the path it was clicked on.
func (s *Site) Clicks() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.clicks)
}

// Tabs returns how many tabs were opened.
func (s *Site) Tabs() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tabs
}

type tab struct {
	site *Site
	role string
	path string
}

func (t *tab) Visit(_ context.Context, url string) (explore.Page, error) {
	return t.at(t.site.serve(t.role, strings.TrimPrefix(url, t.site.Base), nil)), nil
}

// at remembers the path of the page the tab ends on.
func (t *tab) at(p explore.Page) explore.Page {
	t.path = strings.TrimPrefix(p.URL, t.site.Base)
	return p
}

// Click applies the Click of selector on the current page; a click that asks with a dialog does
// nothing.
func (t *tab) Click(_ context.Context, selector string) (explore.Page, error) {
	return t.click(selector, false), nil
}

func (t *tab) click(selector string, confirm bool) explore.Page {
	s := t.site
	s.mu.Lock()
	s.clicks = append(s.clicks, t.path+" "+selector)
	verb := "click "
	if confirm {
		verb = "confirm "
	}
	s.events = append(s.events, verb+t.path+" "+selector)
	sp := s.Pages[t.path]
	c, ok := sp.Clicks[selector]
	s.mu.Unlock()
	if ok && c.Dialog && !confirm {
		p := s.page(sp.Page, t.path, nil)
		p.Requests, p.Confirmed = nil, true
		return p
	}
	if ok && c.Do != nil {
		c.Do(s)
	}
	if ok && c.SignIn != "" {
		t.role = c.SignIn
	}
	if ok && c.Path != "" {
		p := t.at(s.serve(t.role, c.Path, nil))
		p.Requests = append(slices.Clone(c.Page.Requests), p.Requests...)
		p.Confirmed = c.Dialog
		return p
	}
	page := sp.Page
	if ok {
		page = c.Page
	}
	p := s.page(page, t.path, nil)
	p.Requests = slices.Clone(page.Requests)
	p.Confirmed = ok && c.Dialog
	return p
}

func (t *tab) Submit(_ context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	s := t.site
	s.mu.Lock()
	s.submissions = append(s.submissions, Submission{Fills: slices.Clone(fills), Submit: submit})
	s.mu.Unlock()
	post := explore.Request{Method: "POST", URL: s.Base + s.LoginPath, Type: "Document", Status: 302}
	if len(fills) == 2 {
		if u, ok := s.Users[fills[0].Value]; ok && u.Password == fills[1].Value {
			t.role = u.Role
			return t.at(s.serve(t.role, s.Landing, &post)), nil
		}
	}
	post.Status = 401
	page := t.at(s.serve("", s.LoginPath, &post))
	page.Status = 401
	return page, nil
}

func (t *tab) Close(context.Context) error { return nil }

// serve answers path for role; first is the request that led to it, such as a login POST.
func (s *Site) serve(role, path string, first *explore.Request) explore.Page {
	s.mu.Lock()
	if s.visits == nil {
		s.visits = map[string]int{}
	}
	s.visits[path]++
	s.mu.Unlock()
	if path == "/" || path == "" {
		switch {
		case role == "" && s.Home != "":
			path = s.Home
		case role == "":
			path = s.LoginPath
		default:
			path = s.Landing
		}
	}
	sp, ok := s.Pages[path]
	switch {
	case !ok:
		sp = SitePage{Public: true, Page: explore.Page{Status: 404, Title: "No encontrado", Fingerprint: "fp:404"}}
	case !sp.Public && role == "":
		if first == nil { // the server redirects, as the browser lists it
			first = &explore.Request{Method: "GET", URL: s.Base + path, Type: "Document", Status: 302}
		}
		path, sp = s.LoginPath, s.Pages[s.LoginPath]
	case len(sp.Roles) > 0 && !slices.Contains(sp.Roles, role):
		sp = SitePage{Page: explore.Page{Status: 403, Title: "Acceso denegado", Fingerprint: "fp:403"}}
	}
	return s.page(sp.Page, path, first)
}

// page completes a recorded page: its URL, status, screenshot, absolute links and main request.
func (s *Site) page(p explore.Page, path string, first *explore.Request) explore.Page {
	p.URL = s.Base + path
	if p.Status == 0 {
		p.Status = 200
	}
	if p.Screenshot == nil {
		p.Screenshot = []byte("png:" + path)
	}
	p.Elements = slices.Clone(p.Elements)
	for i := range p.Elements {
		if h := p.Elements[i].Href; strings.HasPrefix(h, "/") {
			p.Elements[i].Href = s.Base + h
		}
	}
	reqs := slices.Clone(p.Requests)
	if !slices.ContainsFunc(reqs, func(r explore.Request) bool { return r.Type == "Document" }) {
		reqs = append([]explore.Request{{Method: "GET", URL: p.URL, Type: "Document", Status: p.Status}}, reqs...)
	}
	if first != nil {
		reqs = append([]explore.Request{*first}, reqs...)
	}
	p.Requests = reqs
	return p
}

// Launcher is an explore.Launcher that serves Site and records the target it got.
type Launcher struct {
	Site   *Site
	mu     sync.Mutex
	target explore.Target
	closed bool
}

var _ explore.Launcher = (*Launcher)(nil)

// Launch returns a session over the site.
func (l *Launcher) Launch(_ context.Context, t explore.Target) (explore.Session, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.target = t
	return session{Site: l.Site, l: l}, nil
}

// Target returns the target of the last launch.
func (l *Launcher) Target() explore.Target {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.target
}

// Closed reports whether the session was closed.
func (l *Launcher) Closed() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closed
}

type session struct {
	*Site
	l *Launcher
}

func (s session) BaseURL() string { return s.Base }

func (s session) Close(context.Context) error {
	s.l.mu.Lock()
	defer s.l.mu.Unlock()
	s.l.closed = true
	return nil
}
