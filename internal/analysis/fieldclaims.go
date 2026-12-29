package analysis

import (
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// rulePrefix starts the predicate of a rule: "rule:<kind>".
const rulePrefix = "rule:"

// FieldClaims joins the rules that the code declares to the fields that the exploration saw, as claims on those
// fields; before, they were lost. A page gets the form that the code links to its route or, without a link, the only
// one that its fields match. A page that nobody saw work, for lack of access, of a link or for an error, gets the
// fields of its form too, for who asks about it. seen are the claims of the exploration, which say the type of each
// input.
func FieldClaims(facts []Fact, entities *model.Model, seen []model.Claim) []model.Claim {
	c := newCatalog(facts)
	broken := c.see(seen)
	if len(c.forms)+len(c.tables) == 0 {
		return nil
	}
	var claims []model.Claim
	for _, s := range entities.Screens {
		if s.Method != "GET" {
			continue
		}
		fields := screenFields(entities, s.ID)
		if len(fields) == 0 && (broken[s.ID] || !hasStates(entities, s.ID)) {
			own := c.declareFields(s, entities)
			claims = append(append(claims, own...), c.tableClaims(s.Route, screenFields(entities, s.ID), own)...)
			continue
		}
		own := c.claimsOf(s.Route, fields)
		claims = append(append(claims, own...), c.tableClaims(s.Route, fields, own)...)
	}
	return claims
}

// see takes what the exploration knows of each field, and returns the screens that failed.
func (c *catalog) see(seen []model.Claim) map[string]bool {
	broken := map[string]bool{}
	for _, s := range seen {
		if strings.HasPrefix(s.Predicate, rulePrefix) {
			c.shows[s.Subject+" "+s.Predicate] = true
		}
		switch {
		case s.Predicate == "type":
			c.types[s.Subject] = s.Value
		case s.Predicate == PredicateSends:
			method, route, _ := strings.Cut(s.Value, " ")
			if to := method + " " + RoutePattern(route); !slices.Contains(c.sends[s.Subject], to) {
				c.sends[s.Subject] = append(c.sends[s.Subject], to)
			}
		case s.Predicate == PredicateComponent:
			if !slices.Contains(c.components[s.Subject], s.Value) {
				c.components[s.Subject] = append(c.components[s.Subject], s.Value)
			}
		case s.Predicate == "tech_status" && s.Value == string(model.TechError):
			broken[s.Subject] = true
		}
	}
	return broken
}

func hasStates(m *model.Model, screen string) bool {
	return slices.ContainsFunc(m.States, func(s model.State) bool { return s.Screen == screen })
}

// claimsOf returns the rules of the code for the fields of a page.
func (c *catalog) claimsOf(route string, fields []model.Field) []model.Claim {
	linked := c.linked(route)
	var plain []string
	for _, f := range fields {
		if object, name := inputName(f.Name); object == "" {
			plain = append(plain, name)
		}
	}
	if len(linked) == 0 {
		if f := c.resembling(plain); f != nil {
			linked = append(linked, f)
		}
	}
	var claims []model.Claim
	for _, f := range fields {
		object, name := inputName(f.Name)
		forms := c.formsOf(f.ID, route, linked)
		if object != "" { // the data model of another object says nothing about this one
			forms = append(slices.DeleteFunc(slices.Clone(forms), func(l *declaredForm) bool { return l.entity }),
				c.entityOf(object)...)
		}
		for _, form := range forms {
			facts := c.shared(f.ID, name, form)
			if form.entity && onlyReads.MatchString(route) {
				facts = slices.DeleteFunc(slices.Clone(facts), ofSaving)
			}
			claims = append(claims, c.ruleClaims(f.ID, facts)...)
		}
	}
	return claims
}

// onlyReads matches the pages that ask for the data of a user that already exists: to sign in, or to recover the
// password.
var onlyReads = regexp.MustCompile(`(?i)(^|/)(sign[-_]?in|log[-_]?in|sessions?(/new)?|passwords?/(new|reset|email)|` +
	`(forgot|lost|recover)[-_]?\w*)(\.\w+)?$`)

// ofSaving reports whether a rule of a data model is only checked when a record is saved. The page to sign in of Devise
// has the inputs of a User too, and it said that the email must not be taken.
func ofSaving(f Fact) bool {
	kind := model.RuleKind(strings.TrimPrefix(f.Predicate, rulePrefix))
	return slices.Contains([]model.RuleKind{model.RuleUnique, model.RuleMinLength, model.RuleMaxLength, model.RuleMin,
		model.RuleMax}, kind)
}

// sentTo returns the forms of the routes that get a field. When a page has it in two forms, to sign in and to sign up,
// and the code has no form for one of them, the other says nothing sure about the field.
func (c *catalog) sentTo(field string) []*declaredForm {
	var out []*declaredForm
	for _, route := range c.sends[field] {
		if len(c.byRoute[route]) == 0 {
			return nil
		}
		for _, scope := range c.byRoute[route] {
			if !slices.Contains(out, c.forms[scope]) {
				out = append(out, c.forms[scope])
			}
		}
	}
	return out
}

// shared returns the facts of a form about a field that also hold in the other forms of the page with it.
func (c *catalog) shared(field, name string, form *declaredForm) []Fact {
	if len(c.components[field]) > 0 || len(c.sentTo(field)) == 0 {
		return form.facts[name]
	}
	return slices.DeleteFunc(slices.Clone(form.facts[name]), func(f Fact) bool {
		return slices.ContainsFunc(c.sends[field], func(route string) bool { return !c.says(route, name, f) })
	})
}

// says reports whether a form that gets a route says a fact about a field.
func (c *catalog) says(route, name string, f Fact) bool {
	return slices.ContainsFunc(c.byRoute[route], func(scope string) bool {
		return slices.ContainsFunc(c.forms[scope].facts[name], func(o Fact) bool {
			return o.Predicate == f.Predicate && o.Value == f.Value
		})
	})
}

// formsOf returns the forms with the rules of a field, from the surest sign to the least: its component, the route
// where it is sent, the page and what that route stores.
func (c *catalog) formsOf(field, route string, linked []*declaredForm) []*declaredForm {
	if len(c.components[field]) > 0 {
		return c.heldBy(field, route)
	}
	if own := c.sentTo(field); len(own) > 0 {
		return own
	}
	if len(linked) > 0 {
		return linked
	}
	if len(c.sends[field]) != 1 {
		return nil
	}
	return c.storedBy(c.sends[field][0])
}

// heldBy returns the form of the component that has a field or, when the code of the component has none, the ones that
// the code joins to the page. Two components with a field of the same name in a page leave no rule to be sure of.
func (c *catalog) heldBy(field, route string) []*declaredForm {
	names := c.components[field]
	if len(names) > 1 {
		return nil
	}
	if f := c.forms[classOf(names[0])]; f != nil && !f.entity {
		return []*declaredForm{f}
	}
	return c.linked(route)
}

// entityOf returns the data model of the object of a form, if any.
func (c *catalog) entityOf(object string) []*declaredForm {
	for _, scope := range sortedScopes(c.forms) {
		if f := c.forms[scope]; f.entity && objectOf(scope) == object {
			return []*declaredForm{f}
		}
	}
	return nil
}

// declareFields adds to entities the fields of the forms that a page nobody opened shows, and returns their claims.
func (c *catalog) declareFields(s model.Screen, entities *model.Model) []model.Claim {
	var claims []model.Claim
	for _, form := range c.linked(s.Route) {
		if !c.shown(s.Route, form) {
			continue
		}
		for _, name := range form.names {
			id := model.FieldID(s.ID, name)
			if !slices.ContainsFunc(entities.Fields, func(f model.Field) bool { return f.ID == id }) {
				entities.Fields = append(entities.Fields, model.Field{ID: id, Screen: s.ID, Name: name})
			}
			for _, f := range form.facts[name] {
				if f.Predicate == PredicateField && f.Value != "" {
					f.Predicate, c.types[id] = "type", f.Value
					claims = append(claims, claimOn(id, f))
				}
			}
			claims = append(claims, c.ruleClaims(id, form.facts[name])...)
		}
	}
	return claims
}

// ruleClaims turns the rules among facts into claims on a field. A custom rule without a value says nothing.
func (c *catalog) ruleClaims(field string, facts []Fact) []model.Claim {
	var out []model.Claim
	text := isText(c.types[field]) && !slices.ContainsFunc(facts, isNumeric)
	for _, f := range strictest(facts) {
		kind, ok := strings.CutPrefix(f.Predicate, rulePrefix)
		if !ok || (kind == string(model.RuleCustom) && f.Value == "") {
			continue
		}
		if text && f.Origin == model.OriginStatic && !fromJava(f) {
			f.Predicate = rulePrefix + string(ofText(model.RuleKind(kind)))
		}
		out = append(out, claimOn(field, f))
	}
	return out
}

// isNumeric reports whether a rule says that the field is a number, also when its input takes any text.
func isNumeric(f Fact) bool {
	return f.Predicate == rulePrefix+string(model.RuleCustom) &&
		slices.Contains([]string{"numeric", "integer", "decimal"}, strings.ToLower(strings.Split(f.Value, ":")[0]))
}

// isText reports whether an input of that type takes a text; an unknown type does not count.
func isText(inputType string) bool {
	return slices.Contains([]string{"text", "email", "password", "textarea", "search", "tel", "url"}, inputType)
}

// fromJava reports whether the code of f is Java, where @Min is always a value, whatever the input looks like: lengths
// have annotations of their own.
func fromJava(f Fact) bool {
	file, _, ok := codeRef(f.Evidence)
	return ok && strings.HasSuffix(file, ".java")
}

// ofText is the kind of a rule on a text: Laravel writes max:255 for a length and for a number, and the static rules do
// not always know which one it is.
func ofText(kind model.RuleKind) model.RuleKind {
	switch kind {
	case model.RuleMax:
		return model.RuleMaxLength
	case model.RuleMin:
		return model.RuleMinLength
	}
	return kind
}

func claimOn(subject string, f Fact) model.Claim {
	c := f.Claim()
	c.Subject = subject
	return c
}
