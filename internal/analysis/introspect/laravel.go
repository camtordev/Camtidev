package introspect

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// errNoJSON is an output without the JSON list of routes.
var errNoJSON = errors.New("introspect: the output has no JSON list of routes")

// laravelRoute is one entry of php artisan route:list --json.
type laravelRoute struct {
	Method     string          `json:"method"`
	URI        string          `json:"uri"`
	Name       *string         `json:"name"`
	Action     string          `json:"action"`
	Middleware json.RawMessage `json:"middleware"`
}

// ParseLaravelRoutes reads the output of php artisan route:list --json. Text before the list, such as a
// deprecation notice, is skipped. Each entry is one route: its method is the first one other than HEAD, its
// URI starts with "/" and its action is the controller without its namespace, as the static analysis names it.
func ParseLaravelRoutes(output string) ([]Route, error) {
	start := strings.Index(output, "[")
	if start < 0 {
		return nil, errNoJSON
	}
	var entries []laravelRoute
	if err := json.NewDecoder(strings.NewReader(output[start:])).Decode(&entries); err != nil {
		return nil, fmt.Errorf("introspect: decode route:list: %w", err)
	}
	routes := make([]Route, 0, len(entries))
	for _, e := range entries {
		r := Route{Method: firstMethod(e.Method), URI: "/" + strings.TrimPrefix(e.URI, "/"),
			Action: shortAction(e.Action), Middleware: middlewareOf(e.Middleware)}
		if e.Name != nil {
			r.Name = *e.Name
		}
		routes = append(routes, r)
	}
	return routes, nil
}

// firstMethod picks GET out of "GET|HEAD" and PUT out of "PUT|PATCH".
func firstMethod(methods string) string {
	parts := strings.Split(methods, "|")
	for _, m := range parts {
		if m != "HEAD" {
			return strings.ToUpper(m)
		}
	}
	return strings.ToUpper(parts[0])
}

// shortAction drops the namespace: App\Http\Controllers\CustomerController@index is CustomerController@index.
func shortAction(action string) string {
	if i := strings.LastIndex(action, `\`); i >= 0 {
		return action[i+1:]
	}
	return action
}

// middlewareOf reads the middleware as a list (Laravel 9 and later) or as one text.
func middlewareOf(raw json.RawMessage) []string {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var text string
	if json.Unmarshal(raw, &text) != nil || text == "" {
		return nil
	}
	var out []string
	for _, m := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == '\n' }) {
		out = append(out, strings.TrimSpace(m))
	}
	return out
}
