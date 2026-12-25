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

// recordSuffix matches the last segment of a page of Rails that has one record for each user: it writes the key of the
// record as if it was a format, /healthy_metric.3 (FitPlan).
var recordSuffix = regexp.MustCompile(`^([a-z]+(?:_[a-z]+)*)\.\d+$`)

// logoutPath matches links that end the session; following them would log the role out. The pages of PHP and the like
// have an extension: logout.php.
var logoutPath = regexp.MustCompile(
	`(?i)(^|/)(log[-_]?out|sign[-_]?out|salir|cerrar[-_]sesion)([-_]\w+)?(\.\w{2,5})?(/|$)`)

// endsSession matches a declared route that is itself the logout; a page after it, such as its confirmation, is not.
var endsSession = regexp.MustCompile(`(?i)(^|/)(\w+[-_])?` +
	`(log[-_]?out|sign[-_]?out|salir|cerrar[-_]sesion)([-_]\w+)?(\.\w{2,5})?/?$`)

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
		} else if i == len(parts)-1 {
			parts[i] = recordSuffix.ReplaceAllString(s, "$1")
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
	// query is the one of a page that shows a record only with it, as "?id=5"; empty for any other.
	query string
}

// sample is the address to open.
func (t target) sample() string {
	if at := strings.IndexByte(t.path, '#'); at >= 0 {
		return t.path[:at] + t.query + t.path[at:]
	}
	return t.path + t.query
}

// hashRoute returns the page of an application that keeps its routes after the "#", as "#/blog/5" for the address
// "/#/blog/5", which is how Vue and Angular do it without a server that helps; "" for a place inside a page.
func hashRoute(u *url.URL) string {
	route := strings.TrimPrefix(u.Fragment, "!")
	if len(route) < 2 || route[0] != '/' {
		return ""
	}
	route, _, _ = strings.Cut(u.EscapedFragment(), "?")
	return "#" + route
}

// withoutHash returns the part of a route that the server knows.
func withoutHash(route string) string {
	page, _, _ := strings.Cut(route, "#")
	return page
}

// recordKey matches the parameter that chooses the record of a page. The others (a search, a page of a list, a
// language) show the same screen without them.
var recordKey = regexp.MustCompile(`(?i)^(\w*[-_])?id$|^[a-z]+Id$|^(code|slug|sku|ref)$`)

// destructivePath matches the addresses that delete a record when they are opened, as delete_product.php?id=5.
var destructivePath = regexp.MustCompile(`(?i)(^|[/_=-])(` + destructiveWords + `)`)

// deletingAddress matches the ones that say it with a whole word, so that opening a list of deleted records is not one.
var deletingAddress = regexp.MustCompile(`(?i:(?:^|[/_=-])(?:` + destructiveWords + `))(?:[^a-z]|$)`)

// maxQuery bounds the query that is kept.
const maxQuery = 200

// recordQuery returns the query of u, with its "?", when it chooses a record and opening it deletes nothing.
func recordQuery(u *url.URL) string {
	if u.RawQuery == "" || len(u.RawQuery) > maxQuery || destructivePath.MatchString(u.Path) ||
		destructivePath.MatchString(u.RawQuery) {
		return ""
	}
	for key, values := range u.Query() {
		if recordKey.MatchString(key) && values[0] != "" {
			return "?" + u.Query().Encode()
		}
	}
	return ""
}

// fileAddress matches the address of a file that a browser shows or keeps, not a page of the system: the photo that
// opens when its thumbnail is clicked, a report to download.
var fileAddress = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp|avif|svg|ico|bmp|tiff?|mp[34]|webm|ogg|wav|mov|avi|` +
	`pdf|zip|rar|7z|t?gz|csv|xlsx?|docx?|pptx?|css|m?js|map|json|xml|txt|woff2?|ttf|eot)$`)

// linkTarget resolves href against base and returns its path when it stays in the same origin and
// is neither a logout link nor a development tool. The fragment is dropped unless it is a route, and the query
// unless it chooses a record.
func linkTarget(base *url.URL, href string) (target, bool) {
	u, err := base.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host != base.Host {
		return target{}, false
	}
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	p += hashRoute(u)
	if logoutPath.MatchString(p) || devTool.MatchString(p) || fileAddress.MatchString(p) {
		return target{}, false
	}
	return target{path: p, pattern: pattern(p), query: recordQuery(u)}, true
}

// plainHost returns the host of u without the port when it is the default one of its scheme, as the browser writes it:
// with ":80" in the base, every link of the system looked like one of another host and nothing was followed.
func plainHost(u *url.URL) string {
	if (u.Scheme == "http" && u.Port() == "80") || (u.Scheme == "https" && u.Port() == "443") {
		return strings.TrimSuffix(u.Host, ":"+u.Port())
	}
	return u.Host
}

// pathOf returns the path of an absolute URL, with its route after the "#" if any, or "" when it does not parse.
func pathOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.EscapedPath() == "" {
		return "/" + hashRoute(u)
	}
	return u.EscapedPath() + hashRoute(u)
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
