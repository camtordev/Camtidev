package explore

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/model"
)

// probeKind is one of the four submissions of a form (CA-EXP-03.1).
type probeKind string

// The submissions of a form, in the order they are made.
const (
	probeEmpty    probeKind = "empty"
	probeInvalid  probeKind = "invalid"
	probeBoundary probeKind = "boundary"
	probeValid    probeKind = "valid"
	// probeAgainSame sends once more what the server just took (repeat.go).
	probeAgainSame probeKind = "repeated"
	// probePartial has values only in the fields that the server asked for (repeat.go).
	probePartial probeKind = "partial"
)

var probeKinds = []probeKind{probeEmpty, probeInvalid, probeBoundary, probeValid}

var numberInText = regexp.MustCompile(`\d+`)

// ruleProbe is the rule a value puts to the test, with its parameters.
type ruleProbe struct {
	kind  model.RuleKind
	param string
}

// urlField is the name of a text field that takes a web address.
var urlField = regexp.MustCompile(`(?i)(^|[_\-\[])(url|website|web_?site|homepage|link)\]?$`)

const exampleDomain = "@example.com"

// serverLengthProbe is the length of the value that probes a length limit only the server knows: one past 255, the
// most common limit of a text column, so any limit up to it answers (HU-EXP-03).
const serverLengthProbe = 256

// defaultValue returns a valid value for a control from its type and constraints, without the LLM.
// An empty value for a select keeps the option it shows.
func defaultValue(e Element) string {
	if e.Tag == "select" {
		return ""
	}
	switch e.Type {
	case "email":
		return "bunji.prueba" + exampleDomain
	case "number", "range":
		return numberIn(e.Min, e.Max)
	case "date":
		return "2026-01-15"
	case "datetime-local":
		return "2026-01-15T10:00"
	case "time":
		return "10:00"
	case "month":
		return "2026-01"
	case "tel":
		return "70000000"
	case "url":
		return "https://example.com"
	case "color":
		return "#336699"
	}
	if freeText(e) && urlField.MatchString(e.Field) {
		return "https://example.com"
	}
	return fitText(e, "Prueba Bunji")
}

// spreadDates makes each date of a form later than the one before. They are written in their order, such as the arrival
// and the departure: a stay that ends on the day it starts is refused, or is one that never meets another.
func spreadDates(fields []Element, values map[string]string) {
	last := map[string]time.Time{}
	for _, e := range fields {
		for _, layout := range []string{"2006-01-02", "2006-01-02T15:04"} {
			t, err := time.Parse(layout, values[e.Field])
			if err != nil {
				continue
			}
			if before, ok := last[layout]; ok && !t.After(before) {
				t = before.AddDate(0, 0, 1)
				values[e.Field] = t.Format(layout)
			}
			last[layout] = t
		}
	}
}

// fitText pads or cuts text to the length limits of e.
func fitText(e Element, text string) string {
	if e.MinLength > len(text) {
		text += strings.Repeat("a", e.MinLength-len(text))
	}
	if e.MaxLength > 0 && len(text) > e.MaxLength {
		text = text[:e.MaxLength]
	}
	return text
}

// numberIn returns a number within the min and max attributes, when they are numbers.
func numberIn(lo, hi string) string {
	if v, err := strconv.ParseFloat(lo, 64); err == nil {
		return formatNumber(v)
	}
	if v, err := strconv.ParseFloat(hi, 64); err == nil && v < 1 {
		return formatNumber(v)
	}
	return "1"
}

func formatNumber(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// invalidValue returns a value of the wrong form for the type of e and the rule it probes; ok is
// false for a type that takes any text.
func invalidValue(e Element) (string, ruleProbe, bool) {
	switch e.Type {
	case "email":
		return "no-es-un-correo", ruleProbe{kind: model.RuleEmail}, true
	case "number", "range":
		return "abc", ruleProbe{kind: model.RuleCustom, param: e.Type}, true
	case "date":
		return "2026-02-31", ruleProbe{kind: model.RuleCustom, param: e.Type}, true
	case "url":
		return "no es una url", ruleProbe{kind: model.RuleCustom, param: e.Type}, true
	}
	return "", ruleProbe{}, false
}

// boundaryValue returns a value just past a limit of e known from its attributes, or an address
// the application already shows for an email field, which probes a unique rule; ok is false when no
// limit is known.
func boundaryValue(e Element, seenEmail string) (string, ruleProbe, bool) {
	switch {
	case e.MaxLength > 0:
		rp := ruleProbe{kind: model.RuleMaxLength, param: strconv.Itoa(e.MaxLength)}
		return overLength(e, e.MaxLength+1), rp, true
	case isNumber(e.Max):
		v, _ := strconv.ParseFloat(e.Max, 64)
		return formatNumber(v + 1), ruleProbe{kind: model.RuleMax, param: e.Max}, true
	case isNumber(e.Min):
		v, _ := strconv.ParseFloat(e.Min, 64)
		return formatNumber(v - 1), ruleProbe{kind: model.RuleMin, param: e.Min}, true
	case e.MinLength > 1:
		rp := ruleProbe{kind: model.RuleMinLength, param: strconv.Itoa(e.MinLength)}
		return overLength(e, e.MinLength-1), rp, true
	case e.Type == "email" && seenEmail != "":
		return seenEmail, ruleProbe{kind: model.RuleUnique}, true
	case freeText(e):
		// No limit in the page: an overlong value asks the server for its own, which its message names.
		return strings.Repeat("a", serverLengthProbe), ruleProbe{kind: model.RuleMaxLength}, true
	}
	return "", ruleProbe{}, false
}

// overLength returns a value of n characters that keeps the form of an email address when e is an
// email field, so only the length is wrong.
func overLength(e Element, n int) string {
	if e.Type != "email" {
		return strings.Repeat("a", n)
	}
	return strings.Repeat("a", max(1, n-len(exampleDomain))) + exampleDomain
}

// freeText reports whether e takes any text: a text, search or untyped input, or a textarea.
func freeText(e Element) bool {
	return e.Tag == "textarea" || (e.Tag == "input" && (e.Type == "" || e.Type == "text" || e.Type == "search"))
}

// lengthLimitIn returns the limit a message of the server names for a value of serverLengthProbe characters: the
// only number below it ("may not be greater than 50 characters"). A message without one names no limit, and one with
// several does not say which is the limit: a wrong rule is worse than none.
func lengthLimitIn(text string) (string, bool) {
	limit := ""
	for _, m := range numberInText.FindAllString(text, -1) {
		if n, err := strconv.Atoi(m); err != nil || n <= 0 || n >= serverLengthProbe || m == limit {
			continue
		}
		if limit != "" {
			return "", false
		}
		limit = m
	}
	return limit, limit != ""
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return s != "" && err == nil
}

// shortPasswords are the invalid values of a password and of its confirmation: too short for any system with a minimum,
// and not the same, so the server names both rules.
var shortPasswords = []string{"a", "b"}

// shortText is the invalid value of a text: the shortest one, that any minimum length refuses.
const shortText = "a"

// shortValue returns the short value of a password, after others before it, and of a text whose minimum only the server
// may know; "" for any other field.
func shortValue(e Element, passwords int) string {
	switch {
	case e.isPassword() && passwords < len(shortPasswords):
		return shortPasswords[passwords]
	case freeText(e) && e.Pattern == "" && e.MinLength == 0:
		return shortText
	}
	return ""
}

// probeFills returns the values of one submission of f and the rule each field puts to the test.
// Fields that do not take part in the probe get their valid value, so only the probed rule fails.
func probeFills(kind probeKind, f form, valid map[string]string, seenEmail string) ([]Fill, map[string]ruleProbe) {
	fills := make([]Fill, 0, len(f.fields))
	expect := map[string]ruleProbe{}
	passwords := 0
	for _, e := range f.fields {
		value := valid[e.Field]
		var rp ruleProbe
		ok := false
		switch kind {
		case probeEmpty:
			value, rp, ok = "", ruleProbe{kind: model.RuleRequired}, true
		case probeInvalid:
			if v, p, found := invalidValue(e); found {
				value, rp, ok = v, p, true
			} else if short := shortValue(e, passwords); short != "" {
				value = short // the message says which rule it breaks
			}
			if e.isPassword() {
				passwords++
			}
		case probeBoundary:
			if v, p, found := boundaryValue(e, seenEmail); found {
				value, rp, ok = v, p, true
			}
		}
		if ok {
			expect[e.Field] = rp
		}
		fills = append(fills, Fill{Selector: e.Selector, Value: value, Choose: e.Tag == "select" && kind != probeEmpty})
	}
	if kind != probeEmpty {
		for _, e := range f.choices {
			fills = append(fills, Fill{Selector: e.Selector, Choose: true})
		}
	}
	return fills, expect
}
