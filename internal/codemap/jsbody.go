package codemap

import (
	"regexp"
	"slices"
	"strings"
)

// handler reads one argument of a route: a function written there, or one of another file.
func (p *jsProject) handler(r *Route, f *file, arg string) {
	name, _ := call(arg)
	if strings.Contains(arg, "=>") || strings.HasPrefix(arg, "function") || strings.HasPrefix(arg, "async") {
		p.body(r, f, arg)
		return
	}
	if strings.HasPrefix(arg, "[") {
		for _, x := range split(inside(arg, 0)) {
			p.handler(r, f, x)
		}
		return
	}
	if !jsWord.MatchString(name) {
		return
	}
	if in := split(inside(arg, strings.IndexByte(arg, '('))); len(in) > 0 &&
		regexp.MustCompile(`(?i)async|catch|wrap|handler`).MatchString(name) {
		p.handler(r, f, in[0])
		return
	}
	g, body := p.t.jsFunc(f, name)
	if body != "" {
		r.Handler = name
		p.body(r, g, body)
	}
}

// jsFunc finds a function by its name, in the file or in the one that it is imported from.
func (t *tree) jsFunc(f *file, name string) (*file, string) {
	head, tail, dotted := strings.Cut(name, ".")
	if dotted {
		if g, _ := t.jsFrom(f, head); g != nil {
			return g, jsFuncIn(g, tail[strings.LastIndexByte(tail, '.')+1:])
		}
		return f, jsFuncIn(f, tail)
	}
	if b := jsFuncIn(f, head); b != "" {
		return f, b
	}
	if g, orig := t.jsFrom(f, head); g != nil {
		if orig == "" {
			return g, g.text
		}
		return g, jsFuncIn(g, orig)
	}
	return f, ""
}

func jsFuncIn(f *file, name string) string {
	q := regexp.QuoteMeta(name)
	re := regexp.MustCompile(`(?m)(?:exports\.` + q + `\s*=|(?:const|let|var)\s+` + q +
		`\s*(?::[^=]+)?=|function\s+` + q +
		`\s*\(|^\s*(?:static\s+)?(?:async\s+)?` + q +
		`\s*(?:\([^)]*\)\s*(?::[^{]+)?\{|:\s*(?:async\s*)?(?:function|\()|=\s*(?:async\s*)?\())`)
	m := re.FindStringIndex(f.text)
	if m == nil {
		return ""
	}
	from := m[0]
	for i := from; i < len(f.text); i++ {
		switch c := f.text[i]; {
		case c == '(' || c == '[':
			j := closing(f.text, i)
			if j < 0 {
				return ""
			}
			if in := f.text[i:j]; strings.Contains(in, "=>") || strings.Contains(in,
				"function") { // wrap(async (req, res) => {...})
				return f.text[from : j+1]
			}
			i = j
		case c == '{':
			if j := closing(f.text, i); j > 0 {
				return f.text[from : j+1]
			}
			return ""
		case c == ';', c == '\n' && statementEnds(f.text, i):
			return f.text[from:i]
		case quoteAt(f.text, i):
			i += stringLen(f.text, i) - 1
		}
	}
	return ""
}

var (
	bodyName   = regexp.MustCompile(`\bbody\.(\w+)|\bbody\[['"](\w+)['"]\]|ormData\.get\(\s*['"](\w+)`)
	bodyNames  = regexp.MustCompile(`\{([^{}]*)\}\s*(?::\s*\w+\s*)?=\s*(?:await\s+)?(?:\w+\.)*(?:body\b|json\(\))`)
	helperCall = regexp.MustCompile(`(?:^|[^.\w])(\w+)\s*\(`)
)

// asked are the names that a function reads from the request.
func asked(body string) map[string]bool {
	out := map[string]bool{}
	for _, m := range bodyName.FindAllStringSubmatch(body, -1) {
		out[m[1]+m[2]+m[3]] = true
	}
	for _, m := range bodyNames.FindAllStringSubmatch(body, -1) {
		for _, x := range strings.Split(m[1], ",") {
			if w := strings.FieldsFunc(x, func(r rune) bool {
				return !isLetter(byte(r)) && r != '_' && (r < '0' ||
					r > '9')
			}); len(w) > 0 {
				out[w[0]] = true
			}
		}
	}
	return out
}

// helpers adds the functions of the same file that a handler calls, with the fixed texts that it gives to them.
func (t *tree) helpers(f *file, body string) string {
	out := body
	seen := map[string]bool{"require": true, "if": true, "for": true, "catch": true, "function": true}
	for depth, from := 0, 0; depth < 3 && from < len(out); depth++ {
		text := out[from:]
		from = len(out)
		for _, m := range helperCall.FindAllStringSubmatchIndex(text, -1) {
			name := text[m[2]:m[3]]
			if seen[name] {
				continue
			}
			seen[name] = true
			fn := ""
			args := split(inside(text, m[1]-1))
			if strings.Contains(f.text, "function "+name) || strings.Contains(f.text, name+" =") {
				fn = jsFuncIn(f, name)
			} else if slices.ContainsFunc(args, func(a string) bool {
				return strings.HasSuffix(a, ".body") ||
					a == "body" || a == "data"
			}) {
				_, fn = t.jsFunc(f, name) // A validator of another file.
			}
			if fn == "" || strings.Contains(body, fn) {
				continue
			}
			params := split(inside(fn, strings.IndexByte(fn, '(')))
			for i := range min(len(params), len(args)) {
				if v, ok := str(args[i]); ok {
					fn = strings.ReplaceAll(fn, "${"+params[i]+"}", v)
				}
			}
			out += "\n" + fn
		}
	}
	return out
}

// statementEnds tells whether a line break finishes a statement that has no semicolon.
func statementEnds(s string, i int) bool {
	before, after := strings.TrimRight(s[:i], " \t\r"), strings.TrimLeft(s[i:], " \t\r\n")
	return before != "" && !strings.ContainsRune("=>(,{:", rune(before[len(before)-1])) &&
		(after == "" || !strings.ContainsRune("{=.>:", rune(after[0])))
}

func (p *jsProject) body(r *Route, f *file, body string) {
	p.jsHTML(r, f, body)
	body = p.t.helpers(f, body)
	r.body += body
	for _, m := range jsRender.FindAllStringIndex(body, -1) {
		args := split(inside(body, m[1]-1))
		if len(args) == 0 {
			continue
		}
		if s, ok := str(args[0]); ok && !strings.Contains(s, "${") {
			r.views = addAll(r.views, []string{s})
		} else if s := strs(args[0]); len(s) > 0 && strings.HasSuffix(s[len(s)-1], ".html") {
			r.views = addAll(r.views, []string{strings.TrimLeft(s[len(s)-1], "./")})
		}
	}
	for _, m := range jsRedirect.FindAllStringSubmatch(body, -1) {
		r.redirects = true
		if s, ok := str(m[1]); ok && strings.HasPrefix(s, "/") {
			r.Then = addAll(r.Then, []string{concretePath(s)})
		}
	}
	r.Codes = codesOf(r.body)
	r.Fields = mergeFields(r.Fields, chainRules(body, r.Ref))
	names := asked(body)
	r.Fields = mergeFields(r.Fields, slices.DeleteFunc(guardClauses(body, r.Ref),
		func(x Field) bool { return !names[x.Name] }))
	r.Fields = mergeFields(r.Fields, p.t.schemas(f, body))
}

var checkCall = regexp.MustCompile(`\b(?:body|check|param|assert|checkBody|sanitizeBody)\(\s*['"]([\w.\-]+)['"]`)

// chainRules reads express-validator: body('name').isLength({ min: 3 }).withMessage('...').
func chainRules(body, ref string) []Field {
	var out []Field
	for _, m := range checkCall.FindAllStringSubmatchIndex(body, -1) {
		f := Field{Name: body[m[2]:m[3]], Ref: ref}
		open := m[0] + strings.IndexByte(body[m[0]:], '(')
		first := split(inside(body, open))
		msg := ""
		if len(first) > 1 {
			msg, _ = str(first[1])
		}
		end := closing(body, open)
		if end < 0 {
			continue
		}
		calls, _ := chain(body, end+1)
		for i := 0; i < len(calls); i++ {
			text := msg
			if i+1 < len(calls) && calls[i+1].name == "withMessage" {
				text, _ = str(calls[i+1].args)
			}
			for _, r := range validatorRule(calls[i]) {
				r.Message, r.Ref = text, ref
				f.Rules = append(f.Rules, r)
			}
		}
		out = mergeFields(out, []Field{f})
	}
	return out
}

func validatorRule(c chained) []Rule {
	kw, _ := named(split(inside(c.args, strings.IndexByte(c.args, '{'))))
	var out []Rule
	switch c.name {
	case "notEmpty", "exists":
		out = append(out, Rule{Type: "required"})
	case "isEmail":
		out = append(out, Rule{Type: "email"})
	case "isURL":
		out = append(out, Rule{Type: "url"})
	case "isLength", "len":
		out = append(out, minMax(kw, "minLength", "maxLength")...)
	case "isInt", "isFloat":
		out = append(out, minMax(kw, "min", "max")...)
	case "equals":
		v := c.args[strings.LastIndexByte(c.args, '.')+1:]
		out = append(out, Rule{Type: "equalTo", Value: v})
	case "matches":
		out = append(out, Rule{Type: "pattern", Value: c.args})
	case "custom":
		if taken.MatchString(c.args) {
			out = append(out, Rule{Type: "unique"})
		}
	}
	return out
}

func minMax(kw map[string]string, low, high string) []Rule {
	var out []Rule
	if v := kw["min"]; v != "" {
		out = append(out, Rule{Type: low, Value: v})
	}
	if v := kw["max"]; v != "" {
		out = append(out, Rule{Type: high, Value: v})
	}
	return out
}

var (
	ifStart    = regexp.MustCompile(`\bif\s*\(`)
	notWord    = regexp.MustCompile(`!\s*(?:req\.body\.|validator\.isEmail\(\s*(?:req\.body\.)?|values\.|data\.|\w+\.)?(\w+)\b(?:\)|\s|$|\|)`)
	isEmpty    = regexp.MustCompile(`(?:isEmpty\(\s*(?:req\.body\.)?(\w+)|(?:req\.body\.|values\.)?(\w+)\s*===?\s*(?:''|""))`)
	lengthTest = regexp.MustCompile(`(\w+)\.length\s*(<=?|>=?)\s*(\d+)|isLength\(\s*(?:req\.body\.)?(\w+)\s*,\s*\{\s*min:\s*(\d+)`)
	different  = regexp.MustCompile(`(?:req\.body\.)?(\w*[pP]assword\w*)\s*!==?\s*(?:req\.body\.)?(\w*[pP]assword\w*)`)
	wrapped    = regexp.MustCompile(`\w+\.(?:escape|trim|normalizeEmail)\(([^()]*)\)`)
	notEquals  = regexp.MustCompile(`!\s*(?:\w+\.)?equals\(\s*(?:req\.body\.)?(\w+)\s*,\s*(?:req\.body\.)?(\w+)`)
	repeated   = regexp.MustCompile(`(?i)confirm|repeat|again|2$`)
	notEmail   = regexp.MustCompile(`!\s*(?:\w+\.)?isEmail\(\s*(?:req\.body\.)?(\w+)`)
	aMessage   = regexp.MustCompile("(?:msg|message|error|errors\\.\\w+|push|flash|Error)\\W{1,6}(?:['\"]?\\w+['\"]?\\s*[:,]\\s*)?(['\"`][^'\"`\n]{4,}['\"`])")
	ownField   = regexp.MustCompile(`\berrors\.(\w+)\s*=`)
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
		mail := notEmail.FindStringSubmatch(cond)
		if mail != nil {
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
	return out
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

var (
	schemaUse  = regexp.MustCompile(`\b(?:new\s+)?([A-Z]\w*|\w*[sS]chema)\b\s*[.(]`)
	schemaHead = regexp.MustCompile(`(?:new\s+(?:mongoose\.)?Schema|[zZ]\.object|[jJ]oi\.object(?:\(\))?(?:\.keys)?|yup\.object(?:\(\))?(?:\.shape)?|object)\s*\(\s*\{`)
)

// schemas reads the rules of the models and schemas that a function uses: Mongoose, Zod, Joi and Yup.
func (t *tree) schemas(f *file, body string) []Field {
	var out []Field
	seen := map[string]bool{}
	for _, m := range schemaUse.FindAllStringSubmatch(body, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		g := f
		if x, _ := t.jsFrom(f, m[1]); x != nil {
			g = x
		} else if !regexp.MustCompile(`\b` + m[1] + `\s*=`).MatchString(f.text) {
			continue
		}
		if h := schemaHead.FindStringIndex(g.text); h != nil {
			out = mergeFields(out, schemaFields(g, h[1]-1))
		}
	}
	// A model says how a field is, and does not say that the screen asks for it.
	for i := range out {
		out[i].Type = "model:" + out[i].Type
	}
	return out
}

func schemaFields(f *file, open int) []Field {
	var out []Field
	for _, e := range split(inside(f.text, open)) {
		k := keyword.FindStringSubmatchIndex(e)
		if k == nil {
			continue
		}
		fd := Field{Name: e[k[2]:k[3]], Ref: f.ref(open + max(0, strings.Index(f.text[open:], e)))}
		fd.Rules = schemaRules(e[k[1]:], fd.Ref)
		out = append(out, fd)
	}
	return out
}

func schemaRules(v, ref string) []Rule {
	var out []Rule
	if strings.HasPrefix(v, "{") { // Mongoose.
		kw, _ := named(split(inside(v, 0)))
		for _, x := range [][2]string{{"required", "required"}, {"minlength", "minLength"}, {"maxlength",
			"maxLength"}, {"min", "min"},
			{"max", "max"}, {"unique", "unique"}, {"enum", "in"}} {
			val, ok := kw[x[0]]
			if !ok || val == "false" {
				continue
			}
			r := Rule{Type: x[1], Ref: ref}
			if in := split(inside(val, 0)); strings.HasPrefix(val, "[") && len(in) > 0 && x[0] != "enum" {
				val = in[0]
				if len(in) > 1 {
					r.Message, _ = str(in[1])
				}
			}
			switch x[0] {
			case "enum":
				r.Value = strings.Join(strs(val), ",")
			case "required", "unique":
			default:
				r.Value = val
			}
			out = append(out, r)
		}
		return out
	}
	i := strings.IndexByte(v, '.')
	if i < 0 {
		return nil
	}
	calls, _ := chain(v, i+1)
	zod := strings.HasPrefix(strings.ToLower(v), "z.")
	return builderRules(v, calls, zod, ref)
}

// builderRules reads z.string().min(3, 'Too short') and Joi.string().min(3).required().
func builderRules(v string, calls []chained, zod bool, ref string) []Rule {
	number := strings.Contains(v, "number(")
	required := zod
	var out []Rule
	for _, c := range calls {
		args := split(strings.TrimPrefix(c.args, "."))
		msg, first := "", ""
		if len(args) > 0 {
			first = args[0]
			msg, _ = str(args[len(args)-1])
		}
		switch c.name {
		case "optional", "nullable", "nullish", "default":
			required = false
		case "required":
			required = true
		case "email", "url":
			out = append(out, Rule{Type: c.name, Message: msg, Ref: ref})
		case "min", "max":
			t := c.name
			if !number {
				t += "Length"
			}
			out = append(out, Rule{Type: t, Value: first, Message: msg, Ref: ref})
		case "regex", "pattern", "matches":
			out = append(out, Rule{Type: "pattern", Value: first, Message: msg, Ref: ref})
		case "enum", "valid":
			out = append(out, Rule{Type: "in", Value: strings.Join(strs(c.args), ","), Ref: ref})
		}
	}
	if required {
		out = slices.Insert(out, 0, Rule{Type: "required", Ref: ref})
	}
	return out
}
