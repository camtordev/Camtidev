package introspect

import (
	"errors"
	"regexp"
	"strings"
)

// ginRoute matches a route that Gin prints in debug mode when the application registers it:
// "[GIN-debug] GET    /api/tags    --> example.com/app/articles.TagList (4 handlers)".
var ginRoute = regexp.MustCompile(
	`(?m)^\[GIN-debug\] (GET|POST|PUT|PATCH|DELETE)\s+(/\S*)\s+-->\s+(\S+) \(\d+ handlers\)\s*$`)

// errNoGinRoutes is an output of Gin without routes: the application may set the release mode in its code.
var errNoGinRoutes = errors.New("introspect: Gin printed no routes")

// ParseGinRoutes reads the routes that Gin prints when an application starts in debug mode. The action is the
// handler, without the path of its package.
func ParseGinRoutes(output string) ([]Route, error) {
	var routes []Route
	for _, m := range ginRoute.FindAllStringSubmatch(output, -1) {
		routes = append(routes, Route{Method: m[1], URI: m[2], Action: m[3][strings.LastIndexByte(m[3], '/')+1:]})
	}
	if len(routes) == 0 {
		return nil, errNoGinRoutes
	}
	return routes, nil
}
