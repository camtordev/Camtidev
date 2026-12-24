package explore

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// idSegment matches a path segment that holds data: a number, a UUID or a long hex or base64 key.
var idSegment = regexp.MustCompile(`^(\d+|` +
	`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}|[0-9a-fA-F]{24,})$`)

// logoutPath matches links that end the session; following them would log the role out.
var logoutPath = regexp.MustCompile(`(?i)(^|/)(log[-_]?out|sign[-_]?out|salir|cerrar[-_]sesion)([-_]\w+)?(/|$)`)

// endsSession matches a declared route that is itself the logout; a page after it, such as its confirmation, is not.
var endsSession = regexp.MustCompile(`(?i)(^|/)(\w+[-_])?` +
	`(log[-_]?out|sign[-_]?out|salir|cerrar[-_]sesion)([-_]\w+)?/?$`)

// devTool matches the pages that a development tool of the framework adds to the application (Flask and Django debug
// toolbars, Laravel Debugbar and Ignition, Symfony profiler, Rack Mini Profiler, Rails info). They are not part of the
// system.
var devTool = regexp.MustCompile(`^/(_debug_toolbar|__debug__|_debugbar|_profiler|_wdt|_ignition|` +
	`mini-profiler-resources|rails/info)(/|$)`)

// paramSegment is the placeholder of a data segment in a route pattern.
const paramSegment = "{id}"

// pattern returns the route pattern of a path: every data segment becomes "{id}", so the detail
// of two customers is one route.
func pattern(p string) string {
	if p == "" {
		return "/"
	}
	parts := strings.Split(p, "/")
	for i, s := range parts {
		if idSegment.MatchString(s) {
			parts[i] = paramSegment
		}
	}
	out := strings.Join(parts, "/")
	if len(out) > 1 {
		out = strings.TrimSuffix(out, "/")
	}
	return out
}

// target is a link of a page resolved against the base URL.
type target struct {
	path    string
	pattern string
}

// linkTarget resolves href against base and returns its path when it stays in the same origin and
// is neither a logout link nor a development tool. The fragment and the query are dropped.
func linkTarget(base *url.URL, href string) (target, bool) {
	u, err := base.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host != base.Host {
		return target{}, false
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if logoutPath.MatchString(p) || devTool.MatchString(p) {
		return target{}, false
	}
	return target{path: p, pattern: pattern(p)}, true
}

// plainHost returns the host of u without the port when it is the default one of its scheme, as the browser writes it:
// with ":80" in the base, every link of the system looked like one of another host and nothing was followed.
func plainHost(u *url.URL) string {
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		return strings.TrimSuffix(u.Host, ":"+u.Port())
	}
	return u.Host
}

// pathOf returns the path of an absolute URL, or "" when it does not parse.
func pathOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.EscapedPath() == "" {
		return "/"
	}
	return u.EscapedPath()
}

// Excluded reports whether route matches one of the exclude_paths of config.yml.
func Excluded(rules []string, route string) bool { return excluded(rules, route) }

// excluded reports whether p matches one of the exclude_paths: an exact path, a path.Match
// pattern or a prefix ending in "*".
func excluded(rules []string, p string) bool {
	for _, r := range rules {
		if r == p || r == pattern(p) {
			return true
		}
		if ok, err := path.Match(r, p); err == nil && ok {
			return true
		}
		if prefix, found := strings.CutSuffix(r, "*"); found && strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}
