package pypi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Change is what a list of packages needs so that a pin can be installed.
type Change struct {
	// Version is the one to install instead, or "" to leave it as it is.
	Version string
	// Drop is set for a package that was only published for other systems: the code can only use it there.
	Drop bool
}

// Repair says how to install a pin in this system with a version of Python. A version that was published for it stays,
// unless failed says that its build has just failed; else it is the next one with a file already compiled, which is
// the nearest to what the author had.
func (c *Client) Repair(ctx context.Context, p Pin, python string, failed bool) (Change, error) {
	r, err := c.release(ctx, p.Name, p.Version)
	switch {
	case errors.Is(err, errUnknown):
		return c.next(ctx, p, python) // it was taken away, or never was in the index
	case err != nil:
		return Change{}, err
	case len(r.Files) > 0 && !slices.ContainsFunc(r.Files, forThisSystem):
		return Change{Drop: true}, nil
	case r.fits(python) && !failed:
		return Change{}, nil
	}
	return c.next(ctx, p, python)
}

// forThisSystem reports whether a file can be installed here: it has the sources, or it is compiled for Linux.
func forThisSystem(f published) bool {
	_, _, wheel := wheelTags(f.Name)
	return wheel || !strings.HasSuffix(f.Name, ".whl") && !strings.HasSuffix(f.Name, ".exe")
}

// plainVersion matches a version that is neither a test nor a repetition of another.
var plainVersion = regexp.MustCompile(`^\d+(?:\.\d+)*$`)

// next returns the first version after a pin with a file already compiled for a version of Python.
func (c *Client) next(ctx context.Context, p Pin, python string) (Change, error) {
	data, err := c.get(ctx, c.base+"/pypi/"+url.PathEscape(p.Name)+"/json", maxDocument)
	if errors.Is(err, errUnknown) {
		return Change{}, nil
	}
	if err != nil {
		return Change{}, err
	}
	var all struct {
		Releases map[string][]published `json:"releases"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return Change{}, fmt.Errorf("pypi: read %s: %w", p.Name, err)
	}
	best, from := "", numbers(p.Version)
	for version, files := range all.Releases {
		if !plainVersion.MatchString(version) || slices.Compare(numbers(version), from) <= 0 ||
			best != "" && slices.Compare(numbers(version), numbers(best)) >= 0 {
			continue
		}
		if slices.ContainsFunc(files, func(f published) bool { return f.compiledFor(python) }) {
			best = version
		}
	}
	return Change{Version: best}, nil
}

// compiledFor reports whether a file can be installed as it is with a version of Python.
func (f published) compiledFor(python string) bool {
	if _, _, wheel := wheelTags(f.Name); !wheel || f.Yanked {
		return false
	}
	r := release{Files: []published{f}}
	r.Info.RequiresPython = f.RequiresPython
	return r.fits(python)
}

func numbers(version string) []int {
	var out []int
	for part := range strings.FieldsFuncSeq(version, func(r rune) bool { return r < '0' || r > '9' }) {
		n, _ := strconv.Atoi(part) // the parts only have digits
		out = append(out, n)
	}
	return out
}
