package analysis

import (
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// minColumns is how many fields of a page must be columns of a table for the page to be about its records: one alone,
// such as an email, is in many tables.
const minColumns = 2

// passwordColumn matches the columns where the password of a page is kept, never as it was written.
var passwordColumn = regexp.MustCompile(`(?i)(?:pass|pwd|contrase|clave)`)

// tableClaims returns the rules that only the database has for the fields of a page: a value that no other record can
// repeat, that must be one of another table, or that is too long. A page that asks who the user is, or that searches,
// saves nothing. known are the claims of the code, which already say it better, as what the page itself shows does.
//
// The page is about the table with most of its fields. When several fit equally, only what all of them demand is a
// rule. A page may also save a second record that belongs to the first, as the account of a doctor.
func (c *catalog) tableClaims(route string, fields []model.Field, known []model.Claim) []model.Claim {
	if len(c.tables) == 0 || onlyReads.MatchString(route) || c.asksWho(fields) {
		return nil
	}
	saved := c.saved(fields)
	tables := c.tablesOf(route, saved)
	if len(tables) == 0 {
		return nil
	}
	var out []model.Claim
	for _, f := range saved {
		facts := c.demanded(tables, saved, f)
		if facts == nil && len(tables) == 1 {
			facts = c.demanded(c.belongings(tables[0], saved), saved, f)
		}
		if len(tables) == 1 {
			facts = append(facts, c.savedAs(tables[0], saved, f)...)
		}
		for _, fact := range facts {
			said := c.shows[f.ID+" "+fact.Predicate] || slices.ContainsFunc(known, func(k model.Claim) bool {
				return k.Subject == f.ID && k.Predicate == fact.Predicate
			})
			if !said {
				out = append(out, claimOn(f.ID, fact))
			}
		}
	}
	return out
}

// saved returns the fields that some form of the page sends to be stored.
func (c *catalog) saved(fields []model.Field) []model.Field {
	return slices.DeleteFunc(slices.Clone(fields), func(f model.Field) bool {
		to := c.sends[f.ID]
		return len(to) > 0 && !slices.ContainsFunc(to, func(r string) bool { return !strings.HasPrefix(r, "GET ") })
	})
}

// demanded returns the rules that all the tables give to the column of a field: nil when some has none for it.
func (c *catalog) demanded(tables []*declaredForm, fields []model.Field, f model.Field) []Fact {
	var out []Fact
	for i, t := range tables {
		column := c.columnsOf(t, fields)[f.ID]
		if column == "" || c.types[f.ID] == "password" {
			return nil
		}
		rules := slices.DeleteFunc(slices.Clone(t.facts[column]), func(x Fact) bool {
			return !strings.HasPrefix(x.Predicate, rulePrefix)
		})
		if i == 0 {
			out = rules
			continue
		}
		out = slices.DeleteFunc(out, func(x Fact) bool {
			return !slices.ContainsFunc(rules, func(y Fact) bool {
				return x.Predicate == y.Predicate && x.Value == y.Value
			})
		})
	}
	return out
}

// savedAs returns the rules that the data model of a table declares for the column of a field. The library that saves
// the record checks them, whatever form it comes from: the limits of the User of Computer-Spare-Parts-buying-Market are
// in no form and in no column.
func (c *catalog) savedAs(t *declaredForm, fields []model.Field, f model.Field) []Fact {
	column := c.columnsOf(t, fields)[f.ID]
	if column == "" || c.types[f.ID] == "password" {
		return nil
	}
	things := singulars(t.scope)
	var out []Fact
	for _, scope := range sortedScopes(c.forms) {
		m := c.forms[scope]
		if !things[plainName(scope)] {
			continue
		}
		name := first(m.names, func(n string) bool { return plainName(n) == plainName(column) })
		for _, x := range m.facts[name] {
			known := slices.ContainsFunc(t.facts[column], func(y Fact) bool { return y.Predicate == x.Predicate })
			if strings.HasPrefix(x.Predicate, rulePrefix) && x.Value != "" && !known {
				out = append(out, x)
			}
		}
	}
	return out
}

// columnsOf returns the column of a table where each field is kept: the one with its name, the key of the record that
// the field chooses (patient is patient_id), or one that repeats the name of the table (doctor_name). Each column is of
// one field, and the closest name takes it: with a field username on the page, name is not that column.
func (c *catalog) columnsOf(t *declaredForm, fields []model.Field) map[string]string {
	things, out, taken := singulars(t.scope), map[string]string{}, map[string]bool{}
	for _, same := range []func(name, column string) bool{
		func(name, column string) bool { return column == name },
		func(name, column string) bool { return column == name+"id" },
		func(name, column string) bool { return cutThing(column, things) == name },
		func(name, column string) bool { return cutThing(name, things) == column },
	} {
		for _, f := range fields {
			_, input := inputName(f.Name)
			is := func(column string) bool { return !taken[column] && same(plainName(input), plainName(column)) }
			if c.types[f.ID] == "password" {
				is = passwordColumn.MatchString
			}
			if column := first(t.names, is); column != "" && out[f.ID] == "" {
				out[f.ID], taken[column] = column, true
			}
		}
	}
	return out
}

// cutThing takes the name of the thing of a table off the start of another name; without it, nothing is left.
func cutThing(name string, things map[string]bool) string {
	for _, thing := range sortedNames(things) {
		if rest, ok := strings.CutPrefix(name, thing); ok && rest != "" {
			return rest
		}
	}
	return ""
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	slices.SortFunc(out, func(a, b string) int { return len(b) - len(a) })
	return out
}

func first(names []string, is func(string) bool) string {
	if i := slices.IndexFunc(names, is); i >= 0 {
		return names[i]
	}
	return ""
}

// tablesOf returns the tables with most of the fields as columns, which must be at least half of them. Between two
// that fit equally, the one that the address or the fields of the page name is the one.
func (c *catalog) tablesOf(route string, fields []model.Field) []*declaredForm {
	fields = c.withoutRepeated(fields)
	named := func(t *declaredForm) bool {
		things := singulars(t.scope)
		return things[plainName(resourceOf(strings.TrimSuffix(pageOf(route), "/")))] ||
			slices.ContainsFunc(fields, func(f model.Field) bool {
				object, _ := inputName(f.Name)
				return object != "" && things[plainName(object)]
			})
	}
	var best []*declaredForm
	most, byName := 0, false
	for _, name := range sortedScopes(c.tables) {
		t := c.tables[name]
		shared := len(c.columnsOf(t, fields))
		if shared < max(minColumns, (len(fields)+1)/2) || shared < most || shared == most && byName && !named(t) {
			continue
		}
		if shared > most || named(t) && !byName {
			best = nil
		}
		best, most, byName = append(best, t), shared, named(t)
	}
	if !byName {
		best = c.mainOf(best)
	}
	return best
}

// mainOf returns, of the tables that fit a page equally, the one that more tables point to, when there is one: people
// sign up as users and not as administrators, although both tables have the same columns, because the rest of the
// system is about the first ones.
func (c *catalog) mainOf(tables []*declaredForm) []*declaredForm {
	if len(tables) < 2 {
		return tables
	}
	points := map[string]int{}
	for _, t := range c.tables {
		to := map[string]bool{}
		for _, column := range t.names {
			for _, fact := range t.facts[column] {
				if table, _, _ := strings.Cut(fact.Value, ","); fact.Predicate == rulePrefix+string(model.RuleExists) {
					to[table] = true
				}
			}
		}
		for table := range to {
			points[table]++
		}
	}
	sorted := slices.Clone(tables)
	slices.SortStableFunc(sorted, func(a, b *declaredForm) int { return points[b.scope] - points[a.scope] })
	if points[sorted[0].scope] > points[sorted[1].scope] {
		return sorted[:1]
	}
	return tables
}

// verbs are the last parts of an address that say what a page does, and not what it is about.
var verbs = regexp.MustCompile(`(?i)/(?:create|new|add|edit|update|register|\{[^}]*\})$`)

// pageOf returns the address of a page up to the thing that it is about: /doctors of /doctors/{id}/edit.
func pageOf(route string) string {
	for verbs.MatchString(route) {
		route = verbs.ReplaceAllString(route, "")
	}
	return route
}

// withoutRepeated leaves only the first password: the second one repeats it.
func (c *catalog) withoutRepeated(fields []model.Field) []model.Field {
	seen := false
	return slices.DeleteFunc(slices.Clone(fields), func(f model.Field) bool {
		if c.types[f.ID] != "password" {
			return false
		}
		was := seen
		seen = true
		return was
	})
}

// belongings returns the tables with the record that a page makes together with the one of t: the account of a person,
// on a page that asks for its password. Any other record that t points to was there before.
func (c *catalog) belongings(t *declaredForm, fields []model.Field) []*declaredForm {
	account := slices.ContainsFunc(fields, func(f model.Field) bool { return c.types[f.ID] == "password" }) &&
		first(t.names, passwordColumn.MatchString) == ""
	if !account {
		return nil
	}
	var out []*declaredForm
	for _, column := range t.names {
		for _, fact := range t.facts[column] {
			table, _, _ := strings.Cut(fact.Value, ",")
			other := c.tables[table]
			if fact.Predicate == rulePrefix+string(model.RuleExists) && other != nil &&
				first(other.names, passwordColumn.MatchString) != "" {
				out = append(out, other)
			}
		}
	}
	return out
}

// asksWho reports whether a page only asks for a user and a password.
func (c *catalog) asksWho(fields []model.Field) bool {
	passwords, others := 0, 0
	for _, f := range fields {
		switch c.types[f.ID] {
		case "password":
			passwords++
		case "checkbox", "hidden", "submit":
		default:
			others++
		}
	}
	return passwords == 1 && others <= 1
}
