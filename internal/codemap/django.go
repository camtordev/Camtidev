package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	djangoURL   = regexp.MustCompile(`\b(re_path|path|url)\(`)
	djangoLists = regexp.MustCompile(`urlpatterns\s*(?:\+?=)`)
	appName     = regexp.MustCompile(`(?m)^app_name\s*=\s*(.+)$`)
	mixinGuard  = regexp.MustCompile(
		`(?i)(Login|Permission|UserPasses|Staff|Superuser|Auth|Admin|Owner|Role)\w*(Mixin|Required|View)$`)
)

// djangoAuth are the screens of django.contrib.auth.urls.
var djangoAuth = [][3]string{{"login/", "login", "AuthenticationForm"}, {"logout/", "logout", ""},
	{"password_change/", "password_change", "PasswordChangeForm"}, {"password_change/done/", "password_change_done",
		""},
	{"password_reset/", "password_reset", "PasswordResetForm"}, {"password_reset/done/", "password_reset_done", ""},
	{"reset/<uidb64>/<token>/", "password_reset_confirm", "SetPasswordForm"}, {"reset/done/",
		"password_reset_complete", ""}}

// allauth are the screens of the library django-allauth.
var allauth = [][3]string{{"login/", "account_login", "login password remember"}, {"signup/", "account_signup",
	"email username password1 password2"},
	{"password/change/", "account_change_password", "oldpassword password1 password2"}, {"password/set/",
		"account_set_password", "password1 password2"},
	{"inactive/", "account_inactive", ""}, {"email/", "account_email", "email"}, {"confirm-email/",
		"account_email_verification_sent", ""},
	{"confirm-email/<key>/", "account_confirm_email", ""}, {"password/reset/", "account_reset_password", "email"},
	{"password/reset/done/", "account_reset_password_done", ""}, {"password/reset/key/<key>/",
		"account_reset_password_from_key", "password1 password2"},
	{"password/reset/key/done/", "account_reset_password_from_key_done", ""}, {"social/login/cancelled/",
		"socialaccount_login_cancelled", ""},
	{"social/login/error/", "socialaccount_login_error", ""}, {"social/signup/", "socialaccount_signup", "email"},
	{"social/connections/", "socialaccount_connections", ""}, {"logout/", "account_logout", ""}}

func allauthRoutes(prefix, ref string) []Route {
	var out []Route
	for _, a := range allauth {
		r := Route{Method: "GET", Path: prefix + a[0], Name: a[1], Ref: ref, Page: true, body: "allauth"}
		if a[1] == "account_change_password" || a[1] == "account_set_password" || a[1] == "account_email" ||
			a[1] == "socialaccount_connections" {
			r.Guards = []string{"login_required"}
		}
		for _, n := range strings.Fields(a[2]) {
			f := Field{Name: n, Type: "text", Ref: "allauth"}
			switch {
			case strings.Contains(n, "password"):
				f.Type = "password"
			case n == "email" || n == "remember":
				f.Type = map[string]string{"email": "email", "remember": "checkbox"}[n]
			}
			if n != "remember" {
				f.Rules = []Rule{{Type: "required", Ref: "allauth"}}
			}
			r.Fields = append(r.Fields, f)
		}
		out = append(out, r)
	}
	return out
}

func readDjango(t *tree) ([]Route, bool) {
	var roots []*file
	included := map[string]bool{}
	for _, f := range t.with(".py") {
		if !djangoLists.MatchString(f.text) {
			continue
		}
		roots = append(roots, f)
		for _, m := range djangoURL.FindAllStringIndex(f.text, -1) {
			if g := t.includeOf(f, inside(f.text, m[1]-1)); g != nil {
				included[g.path] = true
			}
		}
	}
	if len(roots) == 0 {
		return nil, false
	}
	var out []Route
	for _, f := range roots {
		if !included[f.path] {
			out = append(out, t.djangoFile(f, "", "", 0)...)
		}
	}
	return out, true
}

// includeOf returns the file of urls that a path(..., include('app.urls')) brings.
func (t *tree) includeOf(f *file, args string) *file {
	_, after, ok := strings.Cut(args, "include(")
	if !ok {
		return nil
	}
	s := strs(after)
	if len(s) > 0 && strings.Contains(s[0], "urls") {
		return t.pyFile(strings.ReplaceAll(s[0], ".", "/"))
	}
	name := strings.Trim(strings.TrimSpace(strings.SplitN(after, ")", 2)[0]), "(")
	g, _ := t.pyImport(f, strings.SplitN(name, ".", 2)[0])
	return g
}

func (t *tree) djangoFile(f *file, prefix, space string, depth int) []Route {
	if depth > 6 {
		return nil
	}
	if m := appName.FindStringSubmatch(f.text); m != nil {
		if v, ok := str(m[1]); ok {
			space = v + ":"
		}
	}
	var out []Route
	for _, m := range djangoURL.FindAllStringSubmatchIndex(f.text, -1) {
		out = append(out, t.djangoEntry(f, m, prefix, space, depth)...)
	}
	return out
}

// djangoEntry reads one path() of a file of urls: another file, the screens of a library or a view.
func (t *tree) djangoEntry(f *file, m []int, prefix, space string, depth int) []Route {
	raw := inside(f.text, m[1]-1)
	args := split(raw)
	if len(args) < 2 {
		return nil
	}
	p, ok := str(args[0])
	if !ok {
		return nil
	}
	p = prefix + strings.TrimPrefix(p, "^")
	if g := t.includeOf(f, raw); g != nil && g != f {
		return t.djangoFile(g, p, space, depth+1)
	}
	if strings.Contains(raw, "django.contrib.auth.urls") {
		return t.djangoAuthRoutes(p, f.ref(m[0]))
	}
	if strings.Contains(raw, "allauth.urls") {
		return allauthRoutes(p, f.ref(m[0]))
	}
	if strings.Contains(args[1], "admin.site") {
		return []Route{{Method: "GET", Path: p, Name: "admin:index", Page: true, Ref: f.ref(m[0]),
			Guards: []string{"staff"},
			Title:  "Django administration", body: "admin"}}
	}
	if strings.Contains(args[1], "include(") {
		return nil
	}
	return t.djangoView(f, args, p, space, f.ref(m[0]))
}

func (t *tree) djangoAuthRoutes(prefix, ref string) []Route {
	var out []Route
	for _, a := range djangoAuth {
		guards := []string(nil)
		if strings.HasPrefix(a[1], "password_change") {
			guards = []string{"login_required"}
		}
		r := Route{Method: "GET", Path: prefix + a[0], Name: a[1], Ref: ref, Page: a[1] != "logout", Guards: guards,
			Fields: t.formOf(&file{}, a[2]), views: []string{"registration/" + a[1] + ".html"}}
		out = append(out, r)
		if a[2] != "" || a[1] == "logout" {
			r.Method, r.Page = "POST", false
			out = append(out, r)
		}
	}
	return out
}

// djangoView follows the second argument of path() to its function or class.
func (t *tree) djangoView(f *file, args []string, p, space, ref string) []Route {
	view, guards := args[1], []string(nil)
	for { // login_required(views.x)
		i := strings.IndexByte(view, '(')
		if i < 0 || strings.HasSuffix(view[:i], ".as_view") {
			break
		}
		if guardWord.MatchString(view[:i]) {
			guards = append(guards, view[:i])
		}
		in := split(inside(view, i))
		if len(in) == 0 {
			return nil
		}
		view = in[0]
	}
	kw, _ := named(args[2:])
	name, _ := str(kw["name"])
	base := Route{Path: p, Name: space + name, Ref: ref, Guards: guards}
	class, inline, isClass := strings.Cut(view, ".as_view(")
	if isClass {
		opts, _ := named(split(strings.TrimSuffix(inline, ")")))
		return t.djangoClass(f, base, class, opts)
	}
	d := t.def(t.viewFile(f, view), "def", view)
	if d == nil {
		base.Method, base.Page = "GET", true
		return []Route{base}
	}
	base.Handler, base.Ref = d.name, d.file.ref(d.off)
	base.Guards = addAll(base.Guards, pyGuards(d.decorators))
	base.Method = "GET"
	t.pyBody(&base, d.file, d.body)
	base.Page = len(base.views) > 0 || (!base.redirects && !strings.Contains(d.body, "Response("))
	out := []Route{base}
	if strings.Contains(d.body, "POST") {
		base.Method, base.Page = "POST", false
		out = append(out, base)
	}
	return out
}

// viewFile is the file that a view of urls.py comes from.
func (t *tree) viewFile(f *file, view string) *file {
	head := strings.SplitN(view, ".", 2)[0]
	if g, _ := t.pyImport(f, head); g != nil {
		return g
	}
	return f
}

// builtinViews are the generic views of Django that show a form and the ones that never show a screen.
var builtinViews = map[string]string{"LoginView": "AuthenticationForm", "PasswordChangeView": "PasswordChangeForm",
	"PasswordResetView": "PasswordResetForm", "PasswordResetConfirmView": "SetPasswordForm"}

func (t *tree) djangoClass(f *file, base Route, class string, opts map[string]string) []Route {
	short := t.original(f, class)
	base.Method, base.Handler = "GET", short
	if short == "PasswordChangeView" {
		base.Guards = addAll(base.Guards, []string{"login_required"})
	}
	c := t.def(t.viewFile(f, class), "class", short)
	if c == nil {
		return t.libraryView(f, base, short, opts)
	}
	base.Ref = c.file.ref(c.off)
	base.Guards = addAll(base.Guards, t.classGuards(c))
	methods := t.methods(c)
	kind := t.viewKind(c)
	t.classFields(&base, c, kind, opts)
	body := ""
	for _, k := range slices.Sorted(maps(methods)) {
		// With its first line, whoever reads the body knows what waits for a form, such as post and form_valid.
		body += "    def " + k + "(self):\n" + strings.TrimLeft(methods[k].body, "\n") + "\n"
	}
	fields := base.Fields
	t.pyBody(&base, c.file, body)
	base.Fields = mergeFields(fields, base.Fields)
	if v, _ := t.attr(c, "template_name"); v != "" {
		if s, ok := str(v); ok {
			base.views = []string{s}
		}
	}
	base.Page = t.classIsPage(c, methods["get"], kind != "" || len(base.views) > 0)
	out := []Route{base}
	if methods["post"] != nil || kind == "form" || kind == "delete" {
		base.Method, base.Page = "POST", false
		out = append(out, base)
	}
	return out
}

// classIsPage tells whether a view class shows a screen: its own get() and RedirectView can say that it does not.
func (t *tree) classIsPage(c, get *pyDef, page bool) bool {
	if get != nil && !pyRender.MatchString(get.body) && !strings.Contains(get.body, "super()") {
		page = !pyRedirect.MatchString(get.body) && !strings.Contains(get.body, "Response(")
	}
	if slices.ContainsFunc(t.lineage(c), func(d *pyDef) bool { return slices.Contains(d.args, "RedirectView") }) {
		return false
	}
	return page
}

// libraryView is a view whose class is not in the project, such as the generic views of Django.
func (t *tree) libraryView(f *file, base Route, short string, opts map[string]string) []Route {
	base.Page = short != "RedirectView" && short != "LogoutView"
	base.Fields = t.formOf(f, builtinViews[short])
	if v, ok := str(opts["template_name"]); ok {
		base.views = []string{v}
	}
	out := []Route{base}
	if len(base.Fields) > 0 {
		base.Method, base.Page = "POST", false
		out = append(out, base)
	}
	return out
}

func maps(m map[string]*pyDef) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// viewKind tells what generic view a class extends.
func (t *tree) viewKind(c *pyDef) string {
	for _, b := range t.lineage(c) {
		for _, a := range b.args {
			switch a = t.original(b.file, a); {
			case a == "DeleteView":
				return "delete"
			case a == "CreateView", a == "UpdateView", a == "FormView", builtinViews[a] != "":
				return "form"
			case a == "ListView", a == "DetailView", a == "TemplateView":
				return "show"
			}
		}
	}
	return ""
}

func (t *tree) classFields(r *Route, c *pyDef, kind string, opts map[string]string) {
	form, at := t.attr(c, "form_class")
	form = cmpOr(form, opts["form_class"])
	if form != "" && at == nil {
		at = c
	}
	if form != "" {
		r.Fields = t.formOf(at.file, form)
		return
	}
	if get := t.methods(c)["get_form_class"]; get != nil {
		if form = t.chosen(get.body); form != "" {
			r.Fields = t.formOf(get.file, form)
			return
		}
	}
	model, at := t.attr(c, "model")
	if kind == "form" && model != "" {
		list, _ := t.attr(c, "fields")
		r.Fields = t.modelFields(at.file, model, list)
	}
	for _, b := range t.lineage(c) {
		for _, a := range b.args {
			r.Fields = mergeFields(r.Fields, t.formOf(b.file, builtinViews[t.original(b.file, a)]))
		}
	}
}

func (t *tree) classGuards(c *pyDef) []string {
	var out []string
	for _, b := range t.lineage(c) {
		for _, d := range b.decorators {
			if strings.HasPrefix(d, "method_decorator") {
				_, args := call(d)
				if len(args) > 0 {
					out = addAll(out, pyGuards(strings.Split(strings.Trim(args[0], "[]"), ",")))
				}
			}
		}
		for _, a := range b.args {
			if a = t.original(b.file, a); a == "PasswordChangeView" {
				out = addAll(out, []string{"login_required"})
			} else if mixinGuard.MatchString(a) && builtinViews[a] == "" {
				out = addAll(out, []string{a})
			}
		}
	}
	if p, _ := t.attr(c, "permission_required"); p != "" {
		out = addAll(out, []string{"permission(" + strings.Join(strs(p), ",") + ")"})
	}
	return out
}
