package codemap

import (
	"regexp"
	"slices"
	"strings"
)

var (
	pyField = regexp.MustCompile(`(?m)^[ \t]+(\w+)[ \t]*(?::[^=\n]+)?=[ \t]*((?:\w+\.)*(\w*(?:Field|Key)))\(`)
	pyRaise = regexp.MustCompile(`ValidationError\(`)
)

// formOf reads the fields of a form class of WTForms or Django; nil when the class is not a form of the project.
func (t *tree) formOf(near *file, name string) []Field {
	c := t.def(near, "class", name)
	if c == nil {
		return t.passwordLength(builtinForm(name))
	}
	var out []Field
	for _, b := range slices.Backward(t.lineage(c)) {
		out = overlay(out, t.modelForm(b))
		out = overlay(out, readFormFields(b))
	}
	for _, b := range t.lineage(c) {
		for _, a := range b.args {
			for _, f := range builtinForm(t.original(b.file, a)) {
				if slices.ContainsFunc(out, func(x Field) bool { return x.Name == f.Name }) || f.Name != "username" ||
					len(out) == 0 {
					out = mergeFields(out, []Field{f})
				}
			}
		}
	}
	out = t.passwordLength(out)
	for _, b := range t.lineage(c) {
		out = t.customRules(b, out)
	}
	return out
}

var minPassword = regexp.MustCompile(
	`MinimumLengthValidator['"],?\s*(?:['"]OPTIONS['"]:\s*\{\s*['"]min_length['"]:\s*(\d+))?`)

// passwordLength adds the limit of AUTH_PASSWORD_VALIDATORS to the new passwords.
func (t *tree) passwordLength(fs []Field) []Field {
	m := minPassword.FindStringSubmatch(t.settings()["AUTH_PASSWORD_VALIDATORS"])
	if m == nil {
		return fs
	}
	for i := range fs {
		if fs[i].Name == "password1" || fs[i].Name == "new_password1" {
			fs[i].Rules = mergeRules(slices.Clone(fs[i].Rules), []Rule{{Type: "minLength", Value: cmpOr(m[1], "8"),
				Ref: "django"}})
		}
	}
	return fs
}

// overlay adds fields; one with the same name replaces the old one, as a subclass does.
func overlay(a, b []Field) []Field {
	for _, f := range b {
		if i := slices.IndexFunc(a, func(x Field) bool { return x.Name == f.Name }); i >= 0 {
			a[i] = f
		} else {
			a = append(a, f)
		}
	}
	return a
}

func readFormFields(c *pyDef) []Field {
	var out []Field
	for _, m := range pyField.FindAllStringSubmatchIndex(c.body, -1) {
		kind := c.body[m[6]:m[7]]
		if kind == "SubmitField" || kind == "HiddenField" || kind == "CSRFTokenField" || strings.HasSuffix(kind,
			"Key") {
			continue
		}
		args := split(inside(c.body, m[1]-1))
		f := Field{Name: c.body[m[2]:m[3]], Ref: c.file.ref(c.start + m[2]), Type: inputType(kind)}
		kw, rest := named(args)
		if wtf := len(rest) > 0 || kw["validators"] != ""; wtf {
			wtField(&f, kw, rest)
		} else {
			djangoField(&f, kw, kind)
		}
		if len(f.Options) == 0 {
			f.Options = choices(kw["choices"])
		}
		out = append(out, f)
	}
	return out
}

var fieldTypes = []struct{ in, out string }{{"Password", "password"}, {"Email", "email"}, {"Text", "textarea"},
	{"CKEditor", "textarea"}, {"PageDown", "textarea"}, {"Boolean", "checkbox"}, {"MultipleChoice", "select"},
	{"Radio", "radio"},
	{"Choice", "select"}, {"Select", "select"}, {"DateTime", "datetime-local"}, {"Date", "date"}, {"Time", "time"},
	{"Integer", "number"}, {"Decimal", "number"}, {"Float", "number"}, {"File", "file"}, {"Image", "file"}, {"URL",
		"url"},
	{"ForeignKey", "select"}, {"ManyToMany", "select"}, {"OneToOne", "select"}}

func inputType(kind string) string {
	if kind == "TextField" || kind == "StringField" {
		return "text"
	}
	for _, x := range fieldTypes {
		if strings.Contains(kind, x.in) {
			return x.out
		}
	}
	return "text"
}

// wtField reads StringField('Name', validators=[DataRequired(), Length(1, 64)]).
func wtField(f *Field, kw map[string]string, rest []string) {
	if len(rest) > 0 {
		f.Label, _ = str(rest[0])
	}
	if v, ok := str(kw["label"]); ok {
		f.Label = v
	}
	list := kw["validators"]
	if list == "" && len(rest) > 1 && strings.HasPrefix(rest[1], "[") {
		list = rest[1]
	}
	if !strings.HasPrefix(list, "[") {
		return
	}
	for _, v := range split(inside(list, 0)) {
		name, args := call(v)
		k, pos := named(args)
		msg, _ := str(k["message"])
		f.Rules = append(f.Rules, wtRules(name[strings.LastIndexByte(name, '.')+1:], k, pos, msg, f.Ref)...)
	}
}

func wtRules(name string, kw map[string]string, pos []string, msg, ref string) []Rule {
	arg := func(i int, key string) string { return argument(kw, pos, i, key) }
	limits := func(low, high string) (out []Rule) {
		for i, t := range []string{low, high} {
			if v := arg(i, []string{"min", "max"}[i]); v != "" && v != "-1" && v != "0" {
				out = append(out, Rule{Type: t, Value: v, Message: msg, Ref: ref})
			}
		}
		return out
	}
	switch name {
	case "DataRequired", "InputRequired", "Required":
		return []Rule{{Type: "required", Value: "", Message: unquoted(cmpOr(msg, arg(0, ""))), Ref: ref}}
	case "Length":
		return limits("minLength", "maxLength")
	case "NumberRange":
		return limits("min", "max")
	case "Email":
		return []Rule{{Type: "email", Value: "", Message: msg, Ref: ref}}
	case "URL":
		return []Rule{{Type: "url", Value: "", Message: msg, Ref: ref}}
	case "EqualTo":
		return []Rule{{Type: "equalTo", Value: unquoted(arg(0, "fieldname")), Message: msg, Ref: ref}}
	case "Regexp":
		return []Rule{{Type: "pattern", Value: unquoted(arg(0, "regex")), Message: cmpOr(msg,
			unquoted(arg(2, "message"))), Ref: ref}}
	case "FileAllowed":
		return []Rule{{Type: "accept", Value: strings.Join(strs(arg(0, "")), ","), Message: msg, Ref: ref}}
	case "FileRequired":
		return []Rule{{Type: "required", Value: "", Message: msg, Ref: ref}}
	}
	return nil
}

// argument is an argument of a call of Python, given by its name or by its position.
func argument(kw map[string]string, pos []string, i int, key string) string {
	if v := kw[key]; v != "" {
		return v
	}
	if i < len(pos) {
		return pos[i]
	}
	return ""
}

// unquoted takes the text out of its quotes, and leaves what is not a text as it is.
func unquoted(s string) string {
	if v, ok := str(s); ok {
		return v
	}
	return s
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// djangoField reads CharField(max_length=50, required=False, widget=forms.Textarea).
func djangoField(f *Field, kw map[string]string, kind string) {
	f.Label, _ = str(kw["label"])
	msgs := messagesOf(kw["error_messages"])
	if kw["required"] != "False" && kind != "BooleanField" {
		f.Rules = append(f.Rules, Rule{Type: "required", Value: "", Message: msgs["required"], Ref: f.Ref})
	}
	switch w := kw["widget"]; {
	case strings.Contains(w, "Textarea"):
		f.Type = "textarea"
	case strings.Contains(w, "Password"):
		f.Type = "password"
	case strings.Contains(w, "Radio"):
		f.Type = "radio"
	case strings.Contains(w, "Hidden"):
		f.Type = "hidden"
	}
	f.Rules = append(f.Rules, limitsOf(kw, kind, f.Ref, msgs)...)
}

func messagesOf(s string) map[string]string {
	out := map[string]string{}
	if strings.HasPrefix(s, "{") {
		kw, _ := named(split(inside(s, 0)))
		for k, v := range kw {
			out[k], _ = str(v)
		}
	}
	return out
}

func limitsOf(kw map[string]string, kind, ref string, msgs map[string]string) []Rule {
	var out []Rule
	for _, x := range [][2]string{{"min_length", "minLength"}, {"max_length", "maxLength"}, {"min_value", "min"},
		{"max_value", "max"}} {
		if v := kw[x[0]]; v != "" {
			out = append(out, Rule{Type: x[1], Value: v, Message: msgs[x[0]], Ref: ref})
		}
	}
	if strings.Contains(kind, "Email") {
		out = append(out, Rule{Type: "email", Value: "", Message: msgs["invalid"], Ref: ref})
	}
	if strings.Contains(kind, "URL") {
		out = append(out, Rule{Type: "url", Value: "", Message: msgs["invalid"], Ref: ref})
	}
	if v := choiceValues(kw["choices"]); v != "" {
		out = append(out, Rule{Type: "in", Value: v, Message: msgs["invalid_choice"], Ref: ref})
	}
	if kind == "ImageField" {
		out = append(out, Rule{Type: "image", Value: "", Message: msgs["invalid_image"], Ref: ref})
	}
	if kw["unique"] == "True" {
		out = append(out, Rule{Type: "unique", Value: "", Message: msgs["unique"], Ref: ref})
	}
	return out
}

// choices reads [("a", "Label A"), ...]; the label is what the user sees.
func choices(s string) []string {
	if s == "" || strings.IndexByte("([", s[0]) < 0 {
		return nil
	}
	var out []string
	for _, p := range split(inside(s, 0)) {
		if v := strs(p); len(v) > 0 {
			out = append(out, v[len(v)-1])
		}
	}
	return out
}

// choiceValues are the values that the server accepts, which are not always what the user reads.
func choiceValues(s string) string {
	if s == "" || strings.IndexByte("([", s[0]) < 0 {
		return ""
	}
	var out []string
	for _, p := range split(inside(s, 0)) {
		if v := split(inside(p, 0)); len(v) > 0 && strings.IndexByte("([", p[0]) >= 0 {
			if x, ok := str(v[0]); ok {
				out = append(out, x)
			} else {
				out = append(out, v[0])
			}
		}
	}
	return strings.Join(out, ",")
}

// customRules reads validate_name of WTForms and clean_name of Django, with the messages that they raise.
func (t *tree) customRules(c *pyDef, fs []Field) []Field {
	for _, list := range t.py {
		for _, d := range list {
			if d.parent != c || d.kind != "def" {
				continue
			}
			name := strings.TrimPrefix(strings.TrimPrefix(d.name, "validate_"), "clean_")
			i := slices.IndexFunc(fs, func(f Field) bool { return f.Name == name })
			if i < 0 || name == d.name {
				continue
			}
			for _, m := range pyRaise.FindAllStringIndex(d.body, -1) {
				args := split(inside(d.body, m[1]-1))
				if len(args) == 0 {
					continue
				}
				msg, _ := str(args[0])
				fs[i].Rules = append(slices.Clone(fs[i].Rules), Rule{Type: ruleOfText(msg + " " + d.body),
					Message: msg, Ref: d.file.ref(d.start + m[0])})
			}
		}
	}
	return fs
}

var taken = regexp.MustCompile(`(?i)already|in use|taken|exists?\b|registered|duplicate|ya (existe|est)|en uso|unique`)

// ruleOfText names a rule that is known only by its message or by its code.
func ruleOfText(s string) string {
	if taken.MatchString(s) {
		return "unique"
	}
	return "custom"
}
