package analysis

import (
	"slices"
	"strconv"

	"github.com/camtordev/bunji/internal/model"
)

// strictest drops the limits of a field that another one of the same form already implies. A form checks all its rules,
// so of "at least 1" and "at least 8" only the second one says what the field takes: z.string().min(1).min(8). Between
// two sources, or two files, the difference is a contradiction, and the model resolves it (CA-MOD-03.1).
func strictest(facts []Fact) []Fact {
	return slices.DeleteFunc(slices.Clone(facts), func(f Fact) bool {
		return slices.ContainsFunc(facts, func(o Fact) bool { return implies(o, f) })
	})
}

// implies reports whether a value that passes o always passes f, both limits of the same kind of one form.
func implies(o, f Fact) bool {
	if o.Predicate != f.Predicate || o.Origin != f.Origin || fileOf(o) != fileOf(f) {
		return false
	}
	a, errA := strconv.ParseFloat(o.Value, 64)
	b, errB := strconv.ParseFloat(f.Value, 64)
	if errA != nil || errB != nil {
		return false
	}
	switch o.Predicate {
	case rulePrefix + string(model.RuleMin), rulePrefix + string(model.RuleMinLength):
		return a > b
	case rulePrefix + string(model.RuleMax), rulePrefix + string(model.RuleMaxLength):
		return a < b
	}
	return false
}

func fileOf(f Fact) string {
	file, _, _ := codeRef(f.Evidence)
	return file
}
