package introspect

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// routesMarker starts the line of the routes in the output of an introspection script, so that whatever the
// application prints while it loads is not read as routes.
const routesMarker = "BUNJI_ROUTES "

// errNoRoutes is an output without the line of the routes.
var errNoRoutes = errors.New("introspect: the output has no " + strings.TrimSpace(routesMarker) + " line")

// ParseJSONRoutes reads the output of a script of the introspection rules: a line with routesMarker and the routes
// as a JSON list of Route.
func ParseJSONRoutes(output string) ([]Route, error) {
	i := strings.LastIndex(output, routesMarker)
	if i < 0 {
		return nil, errNoRoutes
	}
	line, _, _ := strings.Cut(output[i+len(routesMarker):], "\n")
	var routes []Route
	if err := json.Unmarshal([]byte(line), &routes); err != nil {
		return nil, fmt.Errorf("introspect: decode the routes: %w", err)
	}
	for _, r := range routes {
		if r.Method == "" || !strings.HasPrefix(r.URI, "/") {
			return nil, fmt.Errorf("introspect: route %q %q without a method or a path", r.Method, r.URI)
		}
	}
	return routes, nil
}
