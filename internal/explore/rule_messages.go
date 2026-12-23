package explore

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// The error messages of forms, in English and Spanish, that say by themselves which rule failed.
var (
	rangeMessage = regexp.MustCompile(`(?i)\b(?:between|entre)\s+(\d+)\s+(?:and|y|e|to|a)\s+(\d+)\s+(?:char|car[aá]c)`)
	maxMessage   = regexp.MustCompile(`(?i)(?:\b(?:at most|no more than|(?:greater|longer|more) than|` +
		`maximum(?: is| of)?|exceed|superar|m[aá]s de|mayor (?:a|que)|m[aá]ximo(?: es| de)?|` +
		`como m[aá]ximo))\s+(?:los\s+)?(\d+)\s+(?:char|car[aá]c)`)
	minMessage = regexp.MustCompile(`(?i)(?:\b(?:at least|(?:fewer|less|shorter) than|minimum(?: is| of)?|al menos|` +
		`menos de|menor (?:a|que)|m[ií]nimo(?: es| de)?|como m[ií]nimo))\s+(\d+)\s+(?:char|car[aá]c)`)
	uniqueMessage = regexp.MustCompile(`(?i)\balready\b.*\b(?:use|used|taken|exists?|registered)\b|` +
		`\bya\b.*\b(?:uso|existe|registrad[oa]|tomad[oa]|utilizad[oa])\b`)
	urlMessage   = regexp.MustCompile(`(?i)\b(?:invalid|valid)\s+url\b|\burl\b.*\b(?:invalid|inv[aá]lida|v[aá]lida)\b`)
	emailMessage = regexp.MustCompile(`(?i)\b(?:invalid|valid)\s+e-?mail\b|\be-?mail\b.*\binvalid\b|` +
		`\bcorreo\b.*\b(?:inv[aá]lido|v[aá]lid[oa])(?:\W|$)`)
	// errorCue is a text that complains about a value, not one that only shows it.
	errorCue = regexp.MustCompile(`(?i)can't|cannot|can not|\bmust\b|invalid|is too|required|already|should|doesn't|` +
		`does not|is not|obligatori|\bdebe\b|no puede|inv[aá]lid|no es v[aá]lid|\bya\b|demasiado|requerid`)
)

// rulesIn returns the rules an error message names, with their limits: "between 1 and 60 characters" is a minimum and
// a maximum length. A message that names none gives nothing.
func rulesIn(text string) []ruleProbe {
	if m := rangeMessage.FindStringSubmatch(text); m != nil {
		return []ruleProbe{{kind: model.RuleMaxLength, param: m[2]}, {kind: model.RuleMinLength, param: m[1]}}
	}
	if m := maxMessage.FindStringSubmatch(text); m != nil {
		return []ruleProbe{{kind: model.RuleMaxLength, param: m[1]}}
	}
	if m := minMessage.FindStringSubmatch(text); m != nil {
		return []ruleProbe{{kind: model.RuleMinLength, param: m[1]}}
	}
	switch {
	case uniqueMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleUnique}}
	case urlMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleCustom, param: "url"}}
	case emailMessage.MatchString(text):
		return []ruleProbe{{kind: model.RuleEmail}}
	}
	return nil
}

// provenRules are the rules that a message proves: the ones it names and the one the probe put to the test. A
// message that names a rule is about that one: "Invalid URL." after an overlong value is no length limit.
func provenRules(text string, tested ruleProbe, wasTested bool) []ruleProbe {
	named := rulesIn(text)
	if !wasTested {
		return named
	}
	if tested.kind == model.RuleMaxLength && tested.param == "" {
		if len(named) > 0 {
			return named
		}
		limit, ok := lengthLimitIn(text)
		if !ok {
			return nil
		}
		return []ruleProbe{{kind: model.RuleMaxLength, param: limit}}
	}
	out := []ruleProbe{tested}
	for _, n := range named {
		if n.kind != tested.kind {
			out = append(out, n)
		}
	}
	return out
}

// listedMessage returns the error of the list above a form, as Rails shows it ("Email has already been taken"), that
// starts with the name of the field e; "" when there is none.
func listedMessage(e Element, texts []string) string {
	field := e.Field
	if i := strings.LastIndex(strings.TrimSuffix(field, "]"), "["); i >= 0 {
		field = strings.TrimSuffix(field[i+1:], "]") // user[first_name]
	}
	names := []string{strings.ToLower(strings.TrimSpace(strings.TrimRight(e.Name, " :*"))),
		strings.ToLower(strings.NewReplacer("_", " ", "-", " ").Replace(field))}
	for _, t := range texts {
		low := strings.ToLower(strings.TrimSpace(t))
		if len(low) > 200 || !errorCue.MatchString(low) {
			continue
		}
		for _, n := range names {
			if n != "" && strings.HasPrefix(low, n+" ") {
				return strings.TrimSpace(t)
			}
		}
	}
	return ""
}
