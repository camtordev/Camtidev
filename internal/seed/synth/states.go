package synth

import (
	"regexp"
	"slices"
	"strings"
)

// State is a word that the code of the application gives to a field of a record or compares it with.
type State struct {
	// Of is the variable or the class with the field, or "" when the code does not say it there.
	Of, Column, Value string
	// Declared says that the code declares the type of the field, an enum with this value: any other one is an error.
	Declared bool
}

// stateColumn matches the text columns that hold a state of their record.
var stateColumn = regexp.MustCompile(`(?i)(?:status|state|estado|stage|priority|prioridad|visibility|type|tipo|kind|` +
	`mode|level)$`)

// placeColumn matches the states that are a part of a country.
var placeColumn = regexp.MustCompile(`(?i)address|billing|shipping|country|^state$`)

// bareType matches the names that are of too many things to take the words of another table.
var bareType = regexp.MustCompile(`(?i)^(?:type|tipo|kind|mode|level)$`)

// withStates limits the columns with a state to the words of the code. The first one, which the code uses most, is
// drawn as often as all the others together: it is usually the one of a record that is in use. The columns that the
// database already limits stay as they are, and so do the ones of the roles, which have their own.
func withStates(s *Schema, states []State) {
	for i := range s.Tables {
		t := &s.Tables[i]
		for j := range t.Columns {
			c := &t.Columns[j]
			if len(c.Enum) > 0 || !isText(*c) || isFK(t, c.Name) {
				continue
			}
			if c.Enum = declaredFor(t.Name, *c, states); len(c.Enum) > 0 || roleColumn.MatchString(c.Name) ||
				!stateColumn.MatchString(c.Name) {
				continue
			}
			words := wordsFor(t.Name, *c, states)
			for range len(words) - 1 {
				words = append(words, words[0])
			}
			c.Enum = words
		}
	}
}

// declaredFor returns the values of the enum that the code declares as the type of a column, whatever its name: a
// record with another value breaks each page that reads it.
func declaredFor(table string, c Column, states []State) []string {
	var out []string
	for _, s := range states {
		if s.Declared && plain(s.Column) == plain(c.Name) && names(table, s.Of) {
			out = appendNew(out, s.Value)
		}
	}
	return out
}

// wordsFor returns the words for a column: the ones that the code gives to the records of its table or, when it never
// says of whom they are, the ones of any field with its name.
func wordsFor(table string, c Column, states []State) []string {
	var own, loose []string
	for _, s := range states {
		if plain(s.Column) != plain(c.Name) || c.Len > 0 && len(s.Value) > c.Len {
			continue
		}
		if s.Of != "" && names(table, s.Of) {
			own = appendNew(own, s.Value)
		}
		loose = appendNew(loose, s.Value)
	}
	if len(own) == 0 && !placeColumn.MatchString(c.Name) && !bareType.MatchString(c.Name) {
		return loose
	}
	return own
}

func appendNew(list []string, v string) []string {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// names reports whether a variable or a class is called as the records of a table: account and BankAccount are of
// bank_accounts, and Order is of shop_order.
func names(table, of string) bool {
	one := plain(table)
	switch {
	case strings.HasSuffix(one, "ies"):
		one = strings.TrimSuffix(one, "ies") + "y"
	case strings.HasSuffix(one, "sses"), strings.HasSuffix(one, "xes"):
		one = strings.TrimSuffix(one, "es")
	default:
		one = strings.TrimSuffix(one, "s")
	}
	const shortest = 4 // a shorter name, as "u" or "row", is of anything
	of = plain(of)
	return of == one || of == plain(table) || len(of) >= shortest && strings.HasSuffix(one, of)
}

func plain(name string) string { return strings.ToLower(strings.ReplaceAll(name, "_", "")) }
