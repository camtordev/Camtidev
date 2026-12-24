package explore

import (
	"cmp"
	"regexp"
	"slices"
)

// maxLoginRoutes is how many declared routes are tried as the login page.
const maxLoginRoutes = 5

// loginRoute matches a declared route that names a login in one of its segments: /admin/login, /user/toLogin,
// /signin.html, /loginPage. The word ends there, so that /blog-info is not one.
var loginRoute = regexp.MustCompile(
	`(?i)(log[-_]?in|sign[-_]?in|iniciar[-_]?sesion|acceder)([-_]?(page|form|view|index))?([-_./]|$)`)

// loginRoutes returns the declared routes to try when neither the start page nor its links lead to a login form, such
// as the panel at /admin/v1/login that no page names: a few, the shortest first. Once a role found the form, the others
// go straight to it. The start of a provider login is not a form.
func (r *run) loginRoutes() []string {
	if r.loginPath != "" {
		return []string{r.loginPath}
	}
	var out []string
	for _, p := range r.in.Routes {
		if loginRoute.MatchString(p) && !logoutPath.MatchString(p) && !providerWords.MatchString(p) &&
			!excluded(r.in.Exclude, p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b)) })
	return out[:min(len(out), maxLoginRoutes)]
}
