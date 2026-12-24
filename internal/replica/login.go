package replica

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
)

// DefaultLoginPath is visited when the start page has no login form, as the exploration does.
const DefaultLoginPath = "/login"

// ErrLogin reports a login of a test user that the application did not accept.
var ErrLogin = errors.New("replica: login failed")

// FormLogin logs a test user in to an application with an HTML login form, from the server: it opens
// the start page or LoginPath, fills the user and password fields of the form that has a password,
// keeps its hidden fields (such as a CSRF token) and submits it (ADR-012). Logins built by JavaScript
// are not supported; the session then starts without login.
type FormLogin struct {
	// LoginPath is visited when the start page has no login form; empty means DefaultLoginPath.
	LoginPath string
	// Transport sends the requests; nil uses http.DefaultTransport.
	Transport http.RoundTripper
}

// Login implements Authenticator.
func (f FormLogin) Login(ctx context.Context, upstream string, role RoleLogin) ([]*http.Cookie, error) {
	base, err := url.Parse(upstream)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	client := &http.Client{Jar: jar, Transport: containerTransport{up: base, next: f.Transport}}
	base = &url.URL{Scheme: base.Scheme, Host: appHost(base), Path: base.Path}
	page, at, err := get(ctx, client, base.JoinPath("/"))
	if err != nil {
		return nil, err
	}
	form, ok := findForm(page)
	if !ok {
		path := f.LoginPath
		if path == "" {
			path = DefaultLoginPath
		}
		if page, at, err = get(ctx, client, base.JoinPath(path)); err != nil {
			return nil, err
		}
		if form, ok = findForm(page); !ok {
			return nil, fmt.Errorf("%w: no login form with a password field at %s", ErrLogin, path)
		}
	}
	landing, status, err := form.submit(ctx, client, at, role)
	if err != nil {
		return nil, err
	}
	if _, again := findForm(landing); status >= 400 || again {
		return nil, fmt.Errorf("%w: the application rejected %s (status %d)", ErrLogin, role.Login, status)
	}
	cookies := jar.Cookies(base)
	for _, c := range cookies {
		c.Path, c.HttpOnly, c.SameSite = "/", true, http.SameSiteLaxMode
	}
	return cookies, nil
}

func get(ctx context.Context, client *http.Client, u *url.URL) (string, *url.URL, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	body, resp, err := send(client, req)
	if err != nil {
		return "", nil, err
	}
	return body, resp.Request.URL, nil
}

func send(client *http.Client, req *http.Request) (string, *http.Response, error) {
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", nil, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	return string(b), resp, nil
}

var (
	formRe  = regexp.MustCompile(`(?is)<form\b([^>]*)>(.*?)</form>`)
	inputRe = regexp.MustCompile(`(?is)<input\b([^>]*)>`)
	attrRe  = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

// loginForm is a form with a password field.
type loginForm struct {
	action, method string
	fields         [][2]string
	user, password int
}

// findForm returns the first form of page with a password field and a user field before it.
func findForm(page string) (loginForm, bool) {
	for _, fm := range formRe.FindAllStringSubmatch(page, -1) {
		fa := attrs(fm[1])
		f := loginForm{action: fa["action"], method: strings.ToUpper(fa["method"]), user: -1, password: -1}
		for _, in := range inputRe.FindAllStringSubmatch(fm[2], -1) {
			f.add(in[1])
		}
		if f.password >= 0 && f.user >= 0 {
			return f, true
		}
	}
	return loginForm{}, false
}

// add keeps an input of the form that a browser would send, and marks the user and password fields.
func (f *loginForm) add(input string) {
	a := attrs(input)
	name, typ := a["name"], strings.ToLower(a["type"])
	switch {
	case name == "", typ == "submit", typ == "button", typ == "image", typ == "file":
		return
	case (typ == "checkbox" || typ == "radio") && !hasAttr(input, "checked"):
		return
	case typ == "password" && f.password < 0:
		f.password = len(f.fields)
	case f.password < 0 && (typ == "" || typ == "text" || typ == "email" || typ == "tel"):
		f.user = len(f.fields)
	}
	f.fields = append(f.fields, [2]string{name, a["value"]})
}

// submit sends the form with the credentials of role and returns the landing page and its status.
func (f loginForm) submit(ctx context.Context, client *http.Client, at *url.URL, role RoleLogin) (string, int,
	error) {
	values := url.Values{}
	for i, kv := range f.fields {
		v := kv[1]
		switch i {
		case f.user:
			v = role.Login
		case f.password:
			v = role.Password
		}
		values.Add(kv[0], v)
	}
	action, err := at.Parse(f.action)
	if err != nil {
		return "", 0, fmt.Errorf("%w: form action: %w", ErrLogin, err)
	}
	var req *http.Request
	if f.method == http.MethodGet {
		action.RawQuery = values.Encode()
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, action.String(), nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, action.String(),
			strings.NewReader(values.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Referer", at.String())
		}
	}
	if err != nil {
		return "", 0, fmt.Errorf("%w: %w", ErrLogin, err)
	}
	body, resp, err := send(client, req)
	if err != nil {
		return "", 0, err
	}
	return body, resp.StatusCode, nil
}

func attrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(s, -1) {
		out[strings.ToLower(m[1])] = html.UnescapeString(m[2] + m[3] + m[4])
	}
	return out
}

func hasAttr(s, name string) bool {
	return regexp.MustCompile(`(?i)(^|\s)` + name + `(\s|=|$)`).MatchString(s)
}
