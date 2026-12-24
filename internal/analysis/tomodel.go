package analysis

import (
	"regexp"
	"sort"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// RoutePrefix starts the subject of a route fact: "route:<METHOD> <uri>".
const RoutePrefix = "route:"

// routeParam is a parameter segment of a framework route in any of the syntaxes of the supported stacks:
// {customer} and {id?} (Laravel, Spring, Symfony), :id and :id? (Express, Rails), <username> and <int:id> (Flask,
// Django), [id] and [...slug] (Next.js) and *path (Rails globs). Without the last four a route such as
// /clientes/:id stayed literal: the model kept it as a second screen beside /clientes/{id}, and the exploration
// visited /clientes/:id itself, got a 404 and reported a reachable screen as unreachable.
var routeParam = regexp.MustCompile(`^(` +
	`[^/{}]*(\{[^/{}]+\}[^/{}]*)+|` + // {customer}, {id?}, {uid}-{token}
	`:[A-Za-z_]\w*\??|` + // :id, :slug?
	`<([A-Za-z_]\w*:)?[A-Za-z_]\w*>|` + // <username>, <int:pk>
	`\[(\.\.\.)?[A-Za-z_]\w*\]|` + // [id], [...parts]
	`\*[A-Za-z_]\w*` + // *path
	`)$`)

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
// are counted in skipped: FieldClaims joins the ones of forms to the fields.
func ToModel(facts []Fact, entities *model.Model) (claims []model.Claim, skipped int) {
	known := map[string]bool{}
	for _, s := range entities.Screens {
		known[s.ID] = true
	}
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		if !strings.HasPrefix(f.Subject, RoutePrefix) || !ok || method == "" || f.Predicate == PredicateRouteForm {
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
func DeclaredPaths(facts []Fact) []string { return declared(facts, false) }

// DeclaredPatterns are the GET routes of the facts with a parameter, as sorted, unique patterns such as
// "/product/{id}".
func DeclaredPatterns(facts []Fact) []string { return declared(facts, true) }

// FrameworkAdmin is the action that the introspection gives to the administration panel that a framework adds by itself
// (django.contrib.admin): one route stands for all its pages.
const FrameworkAdmin = "admin.index"

// AdminPaths are the paths of the administration panels of the frameworks, sorted.
func AdminPaths(facts []Fact) []string {
	var out []string
	for _, f := range facts {
		if _, uri, ok := strings.Cut(f.Subject, " "); ok && f.Predicate == "route" && f.Value == FrameworkAdmin {
			out = append(out, RoutePattern(uri))
		}
	}
	sort.Strings(out)
	return out
}

func declared(facts []Fact, withParams bool) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		if !strings.HasPrefix(f.Subject, RoutePrefix) || !ok || !strings.EqualFold(method, "GET") ||
			f.Predicate != "route" {
			continue
		}
		path := RoutePattern(uri)
		if strings.Contains(path, "{") != withParams || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	sort.Strings(out)
	return out
}
