package codemap

import (
	"regexp"
	"slices"
	"strings"
)

// builtinForms are the fields of the forms that Django brings.
var builtinForms = map[string][]string{
	"AuthenticationForm": {"username", "password"}, "UserCreationForm": {"username", "password1", "password2"},
	"PasswordChangeForm": {"old_password", "new_password1", "new_password2"}, "PasswordResetForm": {"email"},
	"SetPasswordForm": {"new_password1", "new_password2"},
}

func builtinForm(name string) []Field {
	name = name[strings.LastIndexByte(name, '.')+1:]
	var out []Field
	for _, n := range builtinForms[name] {
		f := Field{Name: n, Type: "text", Ref: "django", Rules: []Rule{{Type: "required", Ref: "django"}}}
		switch {
		case strings.Contains(n, "password"):
			f.Type = "password"
		case n == "email":
			f.Type = "email"
			f.Rules = append(f.Rules, Rule{Type: "email", Ref: "django"}, Rule{Type: "maxLength", Value: "254",
				Ref: "django"})
		}
		switch {
		case n == "username":
			f.Rules = append(f.Rules, Rule{Type: "maxLength", Value: "150", Ref: "django"})
			if name == "UserCreationForm" {
				f.Rules = append(f.Rules, Rule{Type: "unique", Ref: "django"})
			}
		case strings.HasSuffix(n, "password2") || n == "password2":
			f.Rules = append(f.Rules, Rule{Type: "equalTo", Value: strings.TrimSuffix(n, "2") + "1", Ref: "django"})
		}
		out = append(out, f)
	}
	return out
}

var metaClass = regexp.MustCompile(`(?m)^[ \t]+class[ \t]+Meta\b[^\n]*:`)

// modelForm reads class Meta: model = X, fields = [...].
func (t *tree) modelForm(c *pyDef) []Field {
	m := metaClass.FindStringIndex(c.body)
	if m == nil {
		return nil
	}
	meta := c.body[m[0]:]
	get := func(name string) string {
		if x := regexp.MustCompile(`(?m)^[ \t]+` + name + `[ \t]*=[ \t]*`).FindStringIndex(meta); x != nil {
			return pyValue(meta, x[1])
		}
		return ""
	}
	model := get("model")
	if model == "" {
		return nil
	}
	list := get("fields")
	if list == "" {
		list = "exclude" + get("exclude")
	}
	out := t.modelFields(c.file, model, t.setting(list))
	labels := messagesOf(get("labels"))
	for i := range out {
		out[i].Label = cmpOr(labels[out[i].Name], out[i].Label)
	}
	return out
}

// modelFields reads the fields of a model that a form shows, with the rules of the model.
func (t *tree) modelFields(near *file, model, list string) []Field {
	c := t.def(near, "class", model)
	if c == nil {
		return namedOnly(strs(list))
	}
	var all []Field
	for _, b := range slices.Backward(t.lineage(c)) {
		for _, m := range pyField.FindAllStringSubmatchIndex(b.body, -1) {
			kind := b.body[m[6]:m[7]]
			args := split(inside(b.body, m[1]-1))
			kw, rest := named(args)
			if kw["editable"] == "False" || kw["auto_now"] == "True" || kw["auto_now_add"] == "True" ||
				kind == "AutoField" ||
				kw["primary_key"] == "True" {
				continue
			}
			all = overlay(all, []Field{modelField(b, m, kind, kw, rest)})
		}
	}
	switch {
	case strings.Contains(list, "__all__"):
		return all
	case strings.HasPrefix(list, "exclude"):
		out := strs(list)
		return slices.DeleteFunc(all, func(f Field) bool { return slices.Contains(out, f.Name) })
	}
	var out []Field
	for _, n := range strs(list) {
		if i := slices.IndexFunc(all, func(f Field) bool { return f.Name == n }); i >= 0 {
			out = append(out, all[i])
		} else {
			out = append(out, namedOnly([]string{n})...)
		}
	}
	return out
}

func namedOnly(names []string) []Field {
	var out []Field
	for _, n := range names {
		if n != "__all__" {
			f := Field{Name: n, Type: map[bool]string{true: "email", false: "text"}[n == "email"], Ref: "django"}
			switch n { // These are the fields of the user of Django.
			case "username":
				f.Rules = []Rule{{Type: "required", Ref: f.Ref}, {Type: "maxLength", Value: "150", Ref: f.Ref},
					{Type: "unique", Ref: f.Ref}}
			case "first_name", "last_name":
				f.Rules = []Rule{{Type: "maxLength", Value: "150", Ref: f.Ref}}
			case "email":
				f.Rules = []Rule{{Type: "email", Ref: f.Ref}, {Type: "maxLength", Value: "254", Ref: f.Ref}}
			}
			out = append(out, f)
		}
	}
	return out
}

func modelField(c *pyDef, m []int, kind string, kw map[string]string, rest []string) Field {
	f := Field{Name: c.body[m[2]:m[3]], Ref: c.file.ref(c.start + m[2]), Type: inputType(kind)}
	if kind == "BooleanField" {
		f.Type = "checkbox"
	}
	f.Label, _ = str(kw["verbose_name"])
	if f.Label == "" && len(rest) > 0 {
		f.Label, _ = str(rest[0])
	}
	if kw["choices"] != "" {
		f.Type, f.Options = "select", choices(kw["choices"])
	}
	if kw["blank"] != "True" && kind != "BooleanField" {
		f.Rules = append(f.Rules, Rule{Type: "required", Ref: f.Ref})
	}
	f.Rules = append(f.Rules, limitsOf(kw, kind, f.Ref, nil)...)
	return f
}
