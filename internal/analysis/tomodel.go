package analysis

import (
	"regexp"
	"sort"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// RoutePrefix starts the subject of a route fact: "route:<METHOD> <uri>".
const RoutePrefix = "route:"

// routeParam is a parameter segment of a framework route, such as {customer} or {id?}.
var routeParam = regexp.MustCompile(`^\{[^/{}]+\}$`)

// RoutePattern writes a framework route the way the exploration names screens: with a leading "/" and every
// parameter segment as {id}.
func RoutePattern(uri string) string {
	parts := strings.Split(strings.Trim(uri, "/"), "/")
	for i, p := range parts {
		if routeParam.MatchString(p) {
			parts[i] = "{id}"
		}
	}
	return "/" + strings.Join(parts, "/")
}

// ToModel turns the route facts of the static analysis or the introspection into claims on the screens of
// entities. A route that no screen has yet becomes a hidden screen: the framework declares it but the
// exploration did not show it, so the dev decides in the review whether to show it. Facts about other subjects
// have no entity of the model yet and are counted in skipped.
func ToModel(facts []Fact, entities *model.Model) (claims []model.Claim, skipped int) {
	known := map[string]bool{}
	for _, s := range entities.Screens {
		known[s.ID] = true
	}
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		if !strings.HasPrefix(f.Subject, RoutePrefix) || !ok || method == "" {
			skipped++
			continue
		}
		route := RoutePattern(uri)
		id := model.ScreenID(route, method)
		if !known[id] {
			known[id] = true
			entities.Screens = append(entities.Screens, model.Screen{ID: id, Route: route,
				Method: strings.ToUpper(method), TechStatus: model.TechOK, Visibility: model.VisibilityHidden})
		}
		c := f.Claim()
		c.Subject = id
		claims = append(claims, c)
	}
	return claims, skipped
}

// DeclaredPaths are the GET routes of the facts that the exploration can visit as they are: the ones without
// parameters, as sorted, unique paths. A route with a parameter needs data the analysis does not have.
func DeclaredPaths(facts []Fact) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		if !strings.HasPrefix(f.Subject, RoutePrefix) || !ok || !strings.EqualFold(method, "GET") ||
			f.Predicate != "route" {
			continue
		}
		path := RoutePattern(uri)
		if strings.Contains(path, "{") || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}
