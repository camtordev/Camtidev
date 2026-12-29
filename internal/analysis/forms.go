package analysis

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/model"
)

// Subjects and predicates of the forms and data models that the code declares.
const (
	// FieldPrefix starts the subject of a field of a form: "field:<scope>.<name>".
	FieldPrefix = "field:"
	// EntityPrefix starts the subject of an attribute of a data model: "entity:<scope>.<name>".
	EntityPrefix = "entity:"
	// TablePrefix starts the subject of a column of the database: "table:<table>.<column>".
	TablePrefix = "table:"
	// ActionPrefix starts the subject of a controller action: "form:<Controller>@<method>".
	ActionPrefix = "form:"
	// PredicateField says that a field exists; its value is the type.
	PredicateField = "field"
	// PredicateForm links an action to the form that validates it.
	PredicateForm = "form"
	// PredicateSends says, on a field that the exploration saw, the route that gets it: "POST /links".
	PredicateSends = "sends_to"
	// PredicateComponent says, on a field that the exploration saw, the component of the server that has it.
	PredicateComponent = "component"
	// PredicateRouteForm links a route to a form that it shows or validates.
	PredicateRouteForm = "route.form"
)

// declaredForm is a form or a data model of the code, with the facts of each field by its name.
type declaredForm struct {
	scope  string
	entity bool
	names  []string
	facts  map[string][]Fact
}

// catalog is what the facts say about forms and which routes use them.
type catalog struct {
	forms map[string]*declaredForm
	// tables are the ones of the database, with their columns as fields (tableclaims.go).
	tables map[string]*declaredForm
	// byRoute are the scopes linked to "<METHOD> <pattern>".
	byRoute map[string][]string
	// sends are the routes that get each field when its form is sent: more than one when several forms of a page have
	// it.
	sends map[string][]string
	// components are the names of the components that have each field.
	components map[string][]string
	// types are the types of the inputs that the exploration saw, by field.
	types map[string]string
	// shows are the rules that the exploration saw, as "<field> <predicate>".
	shows map[string]bool
}

// newCatalog reads the forms of facts. A scope never has a dot: the name of the field starts after the first one.
func newCatalog(facts []Fact) *catalog {
	c := &catalog{forms: map[string]*declaredForm{}, tables: map[string]*declaredForm{},
		byRoute: map[string][]string{}, types: map[string]string{}, shows: map[string]bool{},
		sends: map[string][]string{}, components: map[string][]string{}}
	actions := map[string][]string{} // controller action -> scopes
	for _, f := range facts {
		if action, ok := strings.CutPrefix(f.Subject, ActionPrefix); ok && f.Predicate == PredicateForm {
			actions[action] = append(actions[action], f.Value)
		}
		c.add(f)
	}
	c.confirm()
	for _, f := range facts {
		method, uri, ok := strings.Cut(strings.TrimPrefix(f.Subject, RoutePrefix), " ")
		if !ok || !strings.HasPrefix(f.Subject, RoutePrefix) {
			continue
		}
		key := strings.ToUpper(method) + " " + RoutePattern(uri)
		switch f.Predicate {
		case PredicateRouteForm:
			c.link(key, f.Value)
		case "route":
			c.link(key, append([]string{f.Value}, actions[f.Value]...)...)
		}
	}
	return c
}

func (c *catalog) add(f Fact) {
	forms := c.forms
	rest, entity := strings.CutPrefix(f.Subject, EntityPrefix)
	if table, ok := strings.CutPrefix(f.Subject, TablePrefix); ok {
		forms, rest = c.tables, table
	} else if !entity {
		var ok bool
		if rest, ok = strings.CutPrefix(f.Subject, FieldPrefix); !ok {
			return
		}
	}
	scope, name, ok := strings.Cut(rest, ".")
	if !ok || name == "" {
		return
	}
	form := forms[scope]
	if form == nil {
		form = &declaredForm{scope: scope, entity: entity, facts: map[string][]Fact{}}
		forms[scope] = form
	}
	if !slices.Contains(form.names, name) {
		form.names = append(form.names, name)
	}
	form.facts[name] = append(form.facts[name], f)
}

// confirmation ends the name of the field that repeats another one in Laravel.
const confirmation = "_confirmation"

// repeats matches the rules of Laravel that name the field that has to hold the same.
var repeats = regexp.MustCompile(`^(?:same|confirmed):(\w+)$`)

// confirm gives to the field that repeats another one the rule that Laravel declares on the first: two fields are equal
// in both directions, and the user reads it where the second value is written.
func (c *catalog) confirm() {
	for _, scope := range sortedScopes(c.forms) {
		form := c.forms[scope]
		for _, name := range slices.Clone(form.names) {
			for _, f := range form.facts[name] {
				if f.Predicate != rulePrefix+string(model.RuleCustom) {
					continue
				}
				second := name + confirmation
				if m := repeats.FindStringSubmatch(f.Value); m != nil {
					second = m[1]
				} else if f.Value != "equalTo:"+second && f.Value != "confirmed" {
					continue
				}
				f.Subject, f.Value = strings.TrimSuffix(f.Subject, name)+second, "equalTo:"+name
				if !form.says(second, f) {
					c.add(f)
				}
			}
		}
	}
}

// says reports whether a form has a fact about a field, from any source.
func (f *declaredForm) says(field string, x Fact) bool {
	return slices.ContainsFunc(f.facts[field], func(o Fact) bool {
		return o.Predicate == x.Predicate && o.Value == x.Value
	})
}

// link joins the scopes that are forms to a route.
func (c *catalog) link(route string, scopes ...string) {
	for _, s := range scopes {
		if c.forms[s] != nil && !slices.Contains(c.byRoute[route], s) {
			c.byRoute[route] = append(c.byRoute[route], s)
		}
	}
}

// linked returns the forms that the code joins to a page: the ones of its own route with any method, and the ones of
// the route where the convention of the frameworks sends it (/users/create to POST /users, /users/{id}/edit to PUT
// /users/{id}).
func (c *catalog) linked(route string) []*declaredForm {
	keys := []string{"GET " + route, "POST " + route, "PUT " + route, "PATCH " + route}
	if i := strings.LastIndexByte(route, '/'); i > 0 {
		switch parent := route[:i]; route[i+1:] {
		case "create", "new", "add":
			keys = append(keys, "POST "+parent)
		case "edit":
			keys = append(keys, "PUT "+parent, "PATCH "+parent, "POST "+parent)
		}
	}
	var out []*declaredForm
	for _, k := range keys {
		for _, s := range c.byRoute[k] {
			if !slices.Contains(out, c.forms[s]) {
				out = append(out, c.forms[s])
			}
		}
	}
	return out
}

// shown reports whether the GET route itself shows form, so that its fields are the ones of the page.
func (c *catalog) shown(route string, form *declaredForm) bool {
	return !form.entity && (slices.Contains(c.byRoute["GET "+route], form.scope) ||
		slices.Contains(c.byRoute["POST "+route], form.scope))
}

// resembling returns the form that a page without a link shows, by the names of its fields: among the ones that fit,
// the one with more fields on the page. Two that fit equally give none, since one of them would be wrong.
func (c *catalog) resembling(names []string) *declaredForm {
	var best *declaredForm
	most, tie := 1, false // a single field, such as an email, tells nothing
	for _, scope := range sortedScopes(c.forms) {
		f := c.forms[scope]
		shared := len(f.names) - missing(f.names, names)
		if shared < most || !f.fits(names) {
			continue
		}
		tie = shared == most && best != nil
		if shared > most {
			best, most = f, shared
		}
	}
	if tie {
		return nil
	}
	return best
}

// fits reports whether names can be a page with the form: every field of a form is on it. A data model has attributes
// that no page asks for, and lists only the ones with rules, so there it is enough that the page has every attribute
// that is required, or no field that is not an attribute.
func (f *declaredForm) fits(names []string) bool {
	if !f.entity {
		return missing(f.names, names) == 0
	}
	var required []string
	for _, n := range f.names {
		if slices.ContainsFunc(f.facts[n], func(x Fact) bool { return x.Predicate == "rule:required" }) {
			required = append(required, n)
		}
	}
	return missing(names, f.names) == 0 || (len(required) > 0 && missing(required, names) == 0)
}

// missing counts the names of part that whole does not have.
func missing(part, whole []string) int {
	n := 0
	for _, x := range part {
		if !slices.Contains(whole, x) {
			n++
		}
	}
	return n
}

func sortedScopes(m map[string]*declaredForm) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// inputName splits the name of an input: "user[email]" is the attribute email of the object user; "tags[]" is tags.
func inputName(name string) (object, attribute string) {
	name = strings.TrimSuffix(name, "[]")
	i := strings.IndexByte(name, '[')
	if i <= 0 || !strings.HasSuffix(name, "]") {
		return "", name
	}
	return name[:i], strings.ReplaceAll(name[i+1:len(name)-1], "][", ".")
}

// classOf is the name of the class of a component: products.product-form is ProductForm.
func classOf(component string) string {
	var b strings.Builder
	for _, word := range strings.FieldsFunc(component[strings.LastIndexAny(component, ".:")+1:], func(r rune) bool {
		return r == '-' || r == '_'
	}) {
		b.WriteString(strings.ToUpper(word[:1]) + word[1:])
	}
	return b.String()
}

// objectOf is the name that Rails gives in a form to the object of a class: BlogPost is blog_post.
func objectOf(class string) string {
	var b strings.Builder
	for i, r := range class {
		if unicode.IsUpper(r) && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

// screenFields returns the fields of a screen.
func screenFields(m *model.Model, screen string) []model.Field {
	var out []model.Field
	for _, f := range m.Fields {
		if f.Screen == screen {
			out = append(out, f)
		}
	}
	return out
}
