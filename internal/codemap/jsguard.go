package codemap

import (
	"regexp"
	"strings"
)

var (
	ifStart = regexp.MustCompile(`\bif\s*\(`)
	notWord = regexp.MustCompile(
		`!\s*(?:req\.body\.|validator\.isEmail\(\s*(?:req\.body\.)?|values\.|data\.|\w+\.)?(\w+)\b(?:\)|` +
			`\s|$|\|)`)
	isEmpty = regexp.MustCompile(
		`(?:isEmpty\(\s*(?:req\.body\.)?(\w+)|(?:req\.body\.|values\.)?(\w+)\s*===?\s*(?:''|""))`)
	lengthTest = regexp.MustCompile(
		`(\w+)\.length\s*(<=?|>=?)\s*(\d+)|isLength\(\s*(?:req\.body\.)?(\w+)\s*,\s*\{\s*min:\s*(\d+)`)
	different = regexp.MustCompile(`(?:req\.body\.)?(\w*[pP]assword\w*)\s*!==?\s*(?:req\.body\.)?(\w*[pP]assword\w*)`)
	wrapped   = regexp.MustCompile(`\w+\.(?:escape|trim|normalizeEmail)\(([^()]*)\)`)
	notEquals = regexp.MustCompile(`!\s*(?:\w+\.)?equals\(\s*(?:req\.body\.)?(\w+)\s*,\s*(?:req\.body\.)?(\w+)`)
	repeated  = regexp.MustCompile(`(?i)confirm|repeat|again|2$`)
	notEmail  = regexp.MustCompile(`!\s*(?:\w+\.)?isEmail\(\s*(?:req\.body\.)?(\w+)`)
	aMessage  = regexp.MustCompile("(?:msg|message|error|errors\\.\\w+|push|flash|" +
		"Error)\\W{1,6}(?:['\"]?\\w+['\"]?\\s*[:,]\\s*)?(['\"`][^'\"`\n]{4,}['\"`])")
	ownField = regexp.MustCompile(`\berrors\.(\w+)\s*=`)
)

// guardClauses reads the checks written by hand: if (!name) errors.push({ msg: 'Name is required' }).
func guardClauses(body, ref string) []Field {
	var out []Field
	add := func(name string, r Rule) {
		if name != "" && name != "user" && name != "err" && name != "error" && !strings.HasPrefix(name, "is") {
			r.Ref = ref
			out = mergeFields(out, []Field{{Name: name, Ref: ref, Rules: []Rule{r}}})
		}
	}
	for _, m := range ifStart.FindAllStringIndex(body, -1) {
		end := closing(body[:min(len(body), m[1]+300)], m[1]-1) // A longer condition is not the check of a field.
		if end < 0 {
			continue
		}
		cond := wrapped.ReplaceAllString(body[m[1]:end], "$1")
		then := thenPart(body[end+1:])
		msg := ""
		if x := aMessage.FindStringSubmatch(then); x != nil {
			msg, _ = str(x[1])
		}
		if msg == "" {
			continue
		}
		if x := ownField.FindStringSubmatch(then); x != nil { // The code itself says what field the message is for.
			add(x[1], ruleOfCondition(cond, msg))
			continue
		}
		conditionRules(cond, msg, add)
	}
	return out
}

// conditionRules gives to add the rules that a condition checks on each field that it names.
func conditionRules(cond, msg string, add func(string, Rule)) {
	if mail := notEmail.FindStringSubmatch(cond); mail != nil {
		add(mail[1], Rule{Type: "email", Message: msg})
	} else {
		for _, x := range notWord.FindAllStringSubmatch(cond+" ", -1) {
			add(x[1], Rule{Type: "required", Message: msg})
		}
	}
	for _, x := range isEmpty.FindAllStringSubmatch(cond, -1) {
		add(x[1]+x[2], Rule{Type: "required", Message: msg})
	}
	if x := notEquals.FindStringSubmatch(cond); x != nil {
		if repeated.MatchString(x[1]) {
			x[1], x[2] = x[2], x[1]
		}
		add(x[2], Rule{Type: "equalTo", Value: x[1], Message: msg})
	} else if x := different.FindStringSubmatch(cond); x != nil {
		add(x[2], Rule{Type: "equalTo", Value: x[1], Message: msg})
	}
	for _, x := range lengthTest.FindAllStringSubmatch(cond, -1) {
		add(x[1]+x[4], lengthRule(x, msg))
	}
}

func ruleOfCondition(cond, msg string) Rule {
	if x := lengthTest.FindStringSubmatch(cond); x != nil {
		return lengthRule(x, msg)
	}
	switch {
	case taken.MatchString(cond + " " + msg):
		return Rule{Type: "unique", Message: msg}
	case strings.Contains(cond, "@") || strings.Contains(strings.ToLower(cond), "email("):
		return Rule{Type: "email", Message: msg}
	case strings.Contains(cond, "!==") || strings.Contains(cond, "!="):
		return Rule{Type: "custom", Message: msg}
	case strings.HasPrefix(strings.TrimSpace(cond), "!") || strings.Contains(cond, "trim() ===") ||
		strings.Contains(cond, "== ''"):
		return Rule{Type: "required", Message: msg}
	}
	return Rule{Type: "custom", Message: msg}
}

func lengthRule(x []string, msg string) Rule {
	if x[5] != "" {
		return Rule{Type: "minLength", Value: x[5], Message: msg}
	}
	if strings.HasPrefix(x[2], "<") {
		return Rule{Type: "minLength", Value: x[3], Message: msg}
	}
	return Rule{Type: "maxLength", Value: x[3], Message: msg}
}

func thenPart(s string) string {
	s = strings.TrimLeft(s, " \t\n")
	if strings.HasPrefix(s, "{") {
		return inside(s, 0)
	}
	line, _, _ := strings.Cut(s, "\n")
	return line
}
