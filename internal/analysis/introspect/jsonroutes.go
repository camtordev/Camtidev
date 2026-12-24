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

// maxTail bounds the part of an output that an error shows.
const maxTail = 300

// tail returns the end of an output, where a program says why it stopped.
func tail(output string) string {
	output = strings.TrimSpace(output)
	return strings.ToValidUTF8(output[max(0, len(output)-maxTail):], "")
}

// ParseJSONRoutes reads the output of a script of the introspection rules: a line with routesMarker and the routes
// as a JSON list of Route.
func ParseJSONRoutes(output string) ([]Route, error) {
	i := strings.LastIndex(output, routesMarker)
	if i < 0 {
		return nil, fmt.Errorf("%w; it ends with %q", errNoRoutes, tail(output))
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
