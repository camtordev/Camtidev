package analysis

import (
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// minColumns is how many fields of a page must be columns of a table for the page to be about its records: one alone,
// such as an email, is in many tables.
const minColumns = 2

// tableClaims returns the rules that only the database has for the fields of a page: a value that no other record can
// repeat. The table is the one with most of the fields; two that fit equally give none. A page that asks who the user
// is, or that searches, saves nothing. known are the claims of the code, which already say it better.
func (c *catalog) tableClaims(route string, fields []model.Field, known []model.Claim) []model.Claim {
	if len(c.tables) == 0 || onlyReads.MatchString(route) || c.asksWho(fields) {
		return nil
	}
	saved := slices.DeleteFunc(slices.Clone(fields), func(f model.Field) bool {
		to := c.sends[f.ID]
		return len(to) > 0 && !slices.ContainsFunc(to, func(r string) bool { return !strings.HasPrefix(r, "GET ") })
	})
	table := c.tableOf(saved)
	if table == nil {
		return nil
	}
	unique := rulePrefix + string(model.RuleUnique)
	var out []model.Claim
	for _, f := range saved {
		said := slices.ContainsFunc(known, func(k model.Claim) bool {
			return k.Subject == f.ID && k.Predicate == unique
		})
		_, name := inputName(f.Name)
		for _, column := range table.names {
			if said || plainName(column) != plainName(name) {
				continue
			}
			for _, fact := range table.facts[column] {
				if fact.Predicate == unique {
					out = append(out, claimOn(f.ID, fact))
				}
			}
		}
	}
	return out
}

// tableOf returns the table with more of the fields as columns, which must be at least half of them.
func (c *catalog) tableOf(fields []model.Field) *declaredForm {
	var best *declaredForm
	most, tie := 0, false
	for _, name := range sortedScopes(c.tables) {
		t, shared := c.tables[name], 0
		for _, f := range fields {
			_, input := inputName(f.Name)
			if slices.ContainsFunc(t.names, func(column string) bool { return plainName(column) == plainName(input) }) {
				shared++
			}
		}
		if shared < max(minColumns, (len(fields)+1)/2) || shared < most {
			continue
		}
		tie = shared == most
		best, most = t, shared
	}
	if tie {
		return nil
	}
	return best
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
