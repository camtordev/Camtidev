package codemap

import (
	"path"
	"regexp"
	"strings"
)

var (
	nextGate    = regexp.MustCompile(`^(?:.*/)?(?:middleware|proxy)\.(?:ts|js|mjs)$`)
	gateMatcher = regexp.MustCompile(`\bmatcher\s*:\s*`)
	gateAuth    = regexp.MustCompile(`(?i)next-auth|withAuth|getToken|\bauth\b|clerk|session|token|jwt|getUser`)
	entryPath   = regexp.MustCompile(`(?i)/(?:log-?in|sign-?in|sign-?up|register|auth|forgot|reset)\b`)
)

// nextGuards says which screens the middleware of Next closes: the ones that its matcher lists. A screen that the
// function itself names, or an entry such as /login, may be the exception, so it is not said. A matcher that lists what
// it leaves out says nothing of each screen, and that goes to Map.Missing.
func (t *tree) nextGuards(routes []Route) (undecided string) {
	for _, p := range t.paths {
		f := t.files[p]
		if !nextGate.MatchString(p) || !gateAuth.MatchString(f.text) || !t.besideApp(p) {
			continue
		}
		list, rest := gateOf(f.text)
		if len(list) == 0 {
			undecided = f.ref(0)
		}
		for _, x := range list {
			if strings.Contains(x, "(?!") {
				undecided = f.ref(max(0, strings.Index(f.text, x)))
				continue
			}
			closes(routes, x, rest, "login ("+path.Base(p)+")")
		}
	}
	return undecided
}

// gateOf returns what the matcher of a middleware lists, and the code without it.
func gateOf(text string) (list []string, rest string) {
	m := gateMatcher.FindStringIndex(text)
	if m == nil || m[1] >= len(text) {
		return nil, text
	}
	if text[m[1]] == '[' {
		list = strs("[" + inside(text, m[1]) + "]")
	} else if s, ok := str(strings.SplitN(text[m[1]:], "\n", 2)[0]); ok {
		list = []string{s}
	}
	after := m[1]
	if end := closing(text, m[1]); text[m[1]] == '[' && end > 0 {
		after = end
	}
	return list, text[:m[0]] + text[after:]
}

// closes gives the guard to the screens that a matcher includes.
func closes(routes []Route, matcher, code, guard string) {
	for i := range routes {
		p := "/" + strings.Trim(routes[i].Path, "/")
		if gateFits(matcher, p) && !entryPath.MatchString(p) && !namesPath(code, p) {
			routes[i].Guards = addAll(routes[i].Guards, []string{guard})
		}
	}
}

// besideApp reports whether a middleware is in the folder of the project or in the one of its screens: only that one
// runs.
func (t *tree) besideApp(p string) bool {
	dir := path.Dir(p)
	for _, q := range t.paths {
		in := strings.TrimPrefix(q, dir+"/")
		if dir == "." {
			in = strings.TrimPrefix(q, "src/")
		}
		if strings.HasPrefix(in, "app/") || strings.HasPrefix(in, "pages/") || strings.HasPrefix(in, "src/app/") {
			return true
		}
	}
	return false
}

// namesPath reports whether the function of the middleware has this path written, to decide something about it.
func namesPath(code, p string) bool {
	return p != "/" && (strings.Contains(code, `"`+p+`"`) || strings.Contains(code, `'`+p+`'`))
}

// gateFits reports whether a matcher such as /admin/:path* includes a path.
func gateFits(matcher, p string) bool {
	want, got := strings.Split(strings.Trim(matcher, "/"), "/"), strings.Split(strings.Trim(p, "/"), "/")
	for i, w := range want {
		switch {
		case strings.HasPrefix(w, ":") && strings.HasSuffix(w, "*") || w == "(.*)":
			return true
		case strings.HasPrefix(w, ":") && strings.HasSuffix(w, "+"):
			return i < len(got)
		case i >= len(got):
			return false
		case strings.HasPrefix(w, ":"):
		case w != got[i]:
			return false
		}
	}
	return len(want) == len(got)
}
