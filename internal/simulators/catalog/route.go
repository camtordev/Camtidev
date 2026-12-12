package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"text/template"
)

func (r *Route) validate() error {
	if r.Method == "" || !strings.HasPrefix(r.Path, "/") {
		return errors.New("a method and a path starting with / are required")
	}
	if r.Forward == nil && (r.Status < 100 || r.Status > 599) {
		return errors.New("a valid status is required")
	}
	if r.Forward != nil && r.Forward.To == "" {
		return errors.New("forward needs a component")
	}
	if w := r.When; w != nil {
		n := 0
		for _, v := range []string{w.Equals, w.Prefix, w.Contains} {
			if v != "" {
				n++
			}
		}
		if w.Param == "" || n != 1 {
			return errors.New("when needs a param and exactly one of equals, prefix and contains")
		}
	}
	for _, src := range []string{r.Body, r.webhookURL(), r.webhookBody()} {
		if _, err := newTemplate().Funcs(runtimeFuncs(Request{}, 0)).Parse(src); err != nil {
			return fmt.Errorf("template: %w", err)
		}
	}
	return nil
}

func (r *Route) webhookURL() string {
	if r.Webhook == nil {
		return ""
	}
	return r.Webhook.URL
}

func (r *Route) webhookBody() string {
	if r.Webhook == nil {
		return ""
	}
	return r.Webhook.Body
}

// Request is what routes see of an HTTP request.
type Request struct {
	Method string
	Host   string
	Path   string
	Query  url.Values
	Form   url.Values
	// JSON is the body when it is a JSON object, with its top level values.
	JSON map[string]any
	Body []byte
}

// NewRequest reads the parts of r that the routes use. The body is read by the caller and passed in.
func NewRequest(r *http.Request, body []byte) Request {
	req := Request{Method: r.Method, Host: r.Host, Path: r.URL.Path, Query: r.URL.Query(), Body: body}
	ct := r.Header.Get("Content-Type")
	switch {
	case strings.HasPrefix(ct, "application/x-www-form-urlencoded"):
		req.Form, _ = url.ParseQuery(string(body))
	case strings.Contains(ct, "json"):
		_ = json.Unmarshal(body, &req.JSON)
	}
	return req
}

// Param returns the value of a parameter from the query, the form or the JSON body, or "".
func (q Request) Param(name string) string {
	if v := q.Query.Get(name); v != "" {
		return v
	}
	if v := q.Form.Get(name); v != "" {
		return v
	}
	if v, ok := q.JSON[name]; ok {
		return fmt.Sprint(v)
	}
	return ""
}

// Match returns the first route of s that answers the request, or nil.
func (s *Simulator) Match(q Request) *Route {
	for i := range s.Routes {
		r := &s.Routes[i]
		if r.Method == q.Method && pathMatches(r.Path, q.Path) && r.When.holds(q) {
			return r
		}
	}
	return nil
}

func pathMatches(pattern, path string) bool {
	if pattern == path {
		return true
	}
	if strings.HasSuffix(pattern, "/**") {
		return strings.HasPrefix(path, strings.TrimSuffix(pattern, "**"))
	}
	pp, qq := strings.Split(pattern, "/"), strings.Split(path, "/")
	if len(pp) != len(qq) {
		return false
	}
	for i := range pp {
		if pp[i] != "*" && pp[i] != qq[i] {
			return false
		}
	}
	return true
}

func (w *When) holds(q Request) bool {
	if w == nil {
		return true
	}
	v := q.Param(w.Param)
	switch {
	case w.Equals != "":
		return v == w.Equals
	case w.Prefix != "":
		return strings.HasPrefix(v, w.Prefix)
	default:
		return strings.Contains(v, w.Contains)
	}
}

func newTemplate() *template.Template {
	return template.New("route").Option("missingkey=zero").Funcs(template.FuncMap{
		"json": func(v any) string { b, _ := json.Marshal(v); return string(b) },
	})
}

// Render expands the template src over the request. seq is a counter the template can print to make ids that are
// stable across runs.
func Render(src string, q Request, seq int) (string, error) {
	t, err := newTemplate().Funcs(runtimeFuncs(q, seq)).Parse(src)
	if err != nil {
		return "", fmt.Errorf("catalog: template: %w", err)
	}
	var sb strings.Builder
	if err := t.Execute(&sb, q); err != nil {
		return "", fmt.Errorf("catalog: render: %w", err)
	}
	return sb.String(), nil
}

func runtimeFuncs(q Request, seq int) template.FuncMap {
	return template.FuncMap{"param": q.Param, "seq": func() int { return seq }}
}
