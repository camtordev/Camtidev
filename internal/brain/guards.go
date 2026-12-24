package brain

import (
	"regexp"
	"strings"
)

// The middleware of Laravel that decides who enters, by its alias or by the name of its class. The ones for guests
// decide it too, but protect nothing.
var (
	accessAlias = regexp.MustCompile(`(?i)^(auth|can|roles?|permission|role_or_permission|verified|signed)` +
		`(\.[a-z]+)?(:|$)|^password\.confirm`)
	accessClass = regexp.MustCompile(`^(Authenticate|Authorize|EnsureEmailIsVerified|RequirePassword|` +
		`ValidateSignature)\w*(:|$)|Admin`)
	guestClass = regexp.MustCompile(`(?i)^guest|RedirectIfAuthenticated`)
)

// accessGuards returns the middleware that protects a route from the full list that its framework applies, separated by
// commas, without the namespace of each class. "web" or "throttle" protect nothing.
func accessGuards(list string) []string {
	var out []string
	for _, m := range strings.Split(list, ",") {
		name := strings.TrimSpace(m[strings.LastIndexByte(m, '\\')+1:])
		if (accessAlias.MatchString(name) || accessClass.MatchString(name)) && !guestClass.MatchString(name) {
			out = append(out, name)
		}
	}
	return out
}
