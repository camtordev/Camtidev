package filepages

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
	"github.com/camtordev/bunji/internal/model"
)

var (
	// scripts are the extensions of a page.
	scripts = []string{".tsx", ".jsx", ".ts", ".js"}
	// parameter matches a folder or file that stands for data: [id], [...path] or [[...path]].
	parameter = regexp.MustCompile(`^\[{1,2}(?:\.\.\.)?([\w-]+)\]{1,2}$`)
	// group matches a folder that only orders the code: (admin).
	group = regexp.MustCompile(`^\([\w-]+\)$`)
	// intercepted matches a folder that shows a page inside another one: (.)photo, (..)photo.
	intercepted = regexp.MustCompile(`^\(\.{1,3}\)`)
)

// Next returns the pages of the Next.js application at root, a folder of dir: the page files under app and the files
// under pages, each one also inside src; and which of them are only for who signed in.
func Next(ctx context.Context, dir, root string) ([]model.Claim, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(root)), func(name string) bool {
		return slices.Contains(scripts, path.Ext(name))
	})
	if err != nil {
		return nil, fmt.Errorf("filepages: %w", err)
	}
	var out []model.Claim
	var routes []string
	for _, f := range files {
		rel := strings.TrimPrefix(f.Rel, strings.TrimSuffix(root, "/")+"/")
		route, ok := routeOf(strings.TrimPrefix(rel, "src/"))
		if !ok {
			continue
		}
		out = append(out, model.Claim{Subject: "route:GET " + route, Predicate: "route", Value: path.Base(rel),
			Origin: model.OriginStatic, Evidence: []model.Evidence{f.Evidence(1)}})
		routes = append(routes, route)
	}
	return append(out, guards(dir, root, routes)...), nil
}

// routeOf returns the address of the page at rel, and whether it is one.
func routeOf(rel string) (string, bool) {
	name := strings.TrimSuffix(rel, path.Ext(rel))
	folder, rest, ok := strings.Cut(name, "/")
	if !ok {
		return "", false
	}
	switch folder {
	case "app":
		if path.Base(rest) != "page" {
			return "", false
		}
		rest = strings.TrimSuffix(strings.TrimSuffix(rest, "page"), "/")
	case "pages":
		base := path.Base(rest)
		if strings.HasPrefix(rest, "api/") || strings.HasPrefix(base, "_") || base == "404" || base == "500" ||
			strings.HasSuffix(rel, ".d.ts") || strings.Contains(base, ".") {
			return "", false
		}
		if base == "index" {
			rest = strings.TrimSuffix(strings.TrimSuffix(rest, "index"), "/")
		}
	default:
		return "", false
	}
	return address(rest)
}

// address turns the folders of a page into its address, and reports false for the ones that have none of their own.
func address(folders string) (string, bool) {
	var parts []string
	for s := range strings.SplitSeq(folders, "/") {
		switch m := parameter.FindStringSubmatch(s); {
		case s == "" || group.MatchString(s):
		case intercepted.MatchString(s), strings.HasPrefix(s, "@"), strings.HasPrefix(s, "_"):
			return "", false
		case m != nil:
			parts = append(parts, "{"+m[1]+"}")
		default:
			parts = append(parts, s)
		}
	}
	return "/" + strings.Join(parts, "/"), true
}
