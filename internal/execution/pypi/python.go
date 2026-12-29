package pypi

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

// Pin is a package with the version that a project fixes.
type Pin struct{ Name, Version string }

// parallel is how many requests are made at once.
const parallel = 8

// Python returns the version of versions, as "3.11" and the newest first, for which more of pins were published: the
// one where the fewest of them would have to be compiled or refuse to be installed. A package of code of C is written
// for the versions of Python of its day, and its files say which ones. It returns also how many pins do not fit it.
func (c *Client) Python(ctx context.Context, pins []Pin, versions []string) (best string, misses int, err error) {
	releases := make([]release, len(pins))
	errs := make([]error, len(pins))
	turns := make(chan struct{}, parallel)
	var wait sync.WaitGroup
	for i, p := range pins {
		wait.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			releases[i], errs[i] = c.release(ctx, p.Name, p.Version)
			if errors.Is(errs[i], errUnknown) {
				errs[i] = nil // it says nothing of Python
			}
		})
	}
	wait.Wait()
	if err := errors.Join(errs...); err != nil {
		return "", 0, err
	}
	for _, v := range versions {
		n := 0
		for _, r := range releases {
			if !r.fits(v) {
				n++
			}
		}
		if best == "" || n < misses {
			best, misses = v, n
		}
	}
	return best, misses, nil
}

// fits reports whether the release can be installed with a version of Python without being compiled. One without any
// compiled file is of plain Python or is compiled everywhere, so only what it says of itself counts.
func (r release) fits(python string) bool {
	minor, ok := minorOf(python)
	if !ok || !allows(r.Info.RequiresPython, minor) {
		return false
	}
	compiled := false
	for _, f := range r.Files {
		tags, abi, ok := wheelTags(f.Name)
		if !ok {
			continue
		}
		for tag := range strings.SplitSeq(tags, ".") {
			if tag == "py3" || tag == "cp3"+strconv.Itoa(minor) {
				return true
			}
			from, isCP := strings.CutPrefix(tag, "cp3")
			if n, err := strconv.Atoi(from); isCP && err == nil && abi == "abi3" && n <= minor {
				return true
			}
		}
		compiled = true
	}
	return !compiled
}

// wheelTags returns the versions of Python and the binary interface of a compiled file for this system. The files of
// other systems do not count.
func wheelTags(name string) (python, abi string, ok bool) {
	parts := strings.Split(strings.TrimSuffix(name, ".whl"), "-")
	if !strings.HasSuffix(name, ".whl") || len(parts) < 5 {
		return "", "", false
	}
	platform := parts[len(parts)-1]
	if platform != "any" && !strings.Contains(platform, "linux") {
		return "", "", false
	}
	return parts[len(parts)-3], parts[len(parts)-2], true
}

func minorOf(python string) (int, bool) {
	rest, ok := strings.CutPrefix(python, "3.")
	n, err := strconv.Atoi(rest)
	return n, ok && err == nil
}

// bound matches one condition of requires_python on a version 3.
var bound = regexp.MustCompile(`(>=|<=|<|>|==|!=|~=)\s*(\d+)(?:\.(\d+))?`)

// refuses has, for each operator, when a version does not meet it. A version is its major number by a hundred and its
// minor one; whole says that the condition only has the major one. The patch is not known, so ">3.9" lets 3.9 in.
var refuses = map[string]func(v, of int, whole bool) bool{
	">=": func(v, of int, _ bool) bool { return v < of },
	">":  func(v, of int, _ bool) bool { return v < of },
	"<":  func(v, of int, _ bool) bool { return v >= of },
	"<=": func(v, of int, whole bool) bool { return v > of && (!whole || v/100 > of/100) },
	"==": func(v, of int, whole bool) bool { return v/100 != of/100 || !whole && v != of },
	"!=": func(v, of int, whole bool) bool { return !whole && v == of },
	"~=": func(v, of int, _ bool) bool { return v < of || v/100 != of/100 },
}

// allows reports whether a condition as ">=3.7,<3.12" lets Python 3.minor in.
func allows(condition string, minor int) bool {
	for _, m := range bound.FindAllStringSubmatch(condition, -1) {
		major, _ := strconv.Atoi(m[2]) // the expression only takes digits
		of, _ := strconv.Atoi(m[3])
		if refuses[m[1]](300+minor, major*100+of, m[3] == "") {
			return false
		}
	}
	return true
}
