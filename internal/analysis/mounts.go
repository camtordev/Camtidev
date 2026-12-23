package analysis

import (
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/mount"
	"github.com/camtordev/bunji/internal/model"
)

// Prefixer tells the prefixes under which the framework mounts the route declared at a line of a file; it is
// what mount.Table does.
type Prefixer interface {
	// Prefixes returns the prefixes of the route at line of file, nil when the file is not mounted.
	Prefixes(file string, line int) []string
}

var _ Prefixer = (*mount.Table)(nil)

// WithMounts rewrites the route facts declared in a file that another file mounts under a prefix (a Django
// include(), a Flask blueprint, an Express app.use()) so that their subject has the full path, the one the
// running system serves. A file mounted under several prefixes gives one fact per prefix; a route that already
// starts with the prefix is left as it is. It returns the facts, in the same order, and how many it rewrote.
func WithMounts(facts []Fact, p Prefixer) (out []Fact, rewritten int) {
	out = make([]Fact, 0, len(facts))
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		file, line, found := codeRef(f.Evidence)
		if !strings.HasPrefix(f.Subject, RoutePrefix) || !ok || !found {
			out = append(out, f)
			continue
		}
		prefixes := p.Prefixes(file, line)
		if len(prefixes) == 0 {
			out = append(out, f)
			continue
		}
		seen := map[string]bool{}
		for _, prefix := range prefixes {
			full := uri
			if !mount.HasPrefix(uri, prefix) {
				full = mount.Join(prefix, uri)
			}
			if seen[full] {
				continue
			}
			seen[full] = true
			g := f
			g.Subject = RoutePrefix + method + " " + full
			if full != uri {
				rewritten++
			}
			out = append(out, g)
		}
	}
	return out, rewritten
}

// codeRef returns the file and line of the first evidence that points to the source copy ("path:line").
func codeRef(evidence []model.Evidence) (file string, line int, ok bool) {
	for _, e := range evidence {
		if e.Kind != model.EvidenceCode && e.Kind != model.EvidenceLLM {
			continue
		}
		i := strings.LastIndex(e.Ref, ":")
		if i <= 0 {
			continue
		}
		n, err := strconv.Atoi(e.Ref[i+1:])
		if err != nil {
			continue
		}
		return e.Ref[:i], n, true
	}
	return "", 0, false
}
