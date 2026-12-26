package cascade

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// ownName matches the variables with the address of the application itself, or of who may call it, as
// CORS_ALLOWED_ORIGINS or NEXT_PUBLIC_APP_URL.
var ownName = regexp.MustCompile(`(?:^|_)(?:CORS|ORIGINS?|(?:APP|SITE|BASE|PUBLIC|ROOT|HOME|WEB|FRONTEND|CLIENT|` +
	`AUTH|NEXTAUTH|SERVER)_(?:URL|URI|HOST|ORIGIN)|FRONTEND|CALLBACK|REDIRECT)(?:_|$)`)

// webPorts are the ports where the usual frameworks serve the application while it is developed.
var webPorts = []string{"80", "3000", "4200", "5173", "8000", "8080"}

// ownAddress reports whether a variable that points to this machine by default names the application itself and not a
// service that is missing: by its name, or by the port of a component or of a framework. Asking about it stopped two
// of the ten projects of a blind round before they were built (internara, Health-Care).
func ownAddress(rc recipe.Recipe, h ServiceHint) bool {
	u, err := url.Parse(h.Default)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return ownName.MatchString(h.Variable) || slices.Contains(webPorts, u.Port()) ||
		slices.ContainsFunc(rc.Components, func(c recipe.Component) bool { return strconv.Itoa(c.Port) == u.Port() })
}
