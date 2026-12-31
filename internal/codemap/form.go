package codemap

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// from and to are the limits of the form in its file; ownForms leaves them in Ref as "path:line@from-to".
func (f Form) from() int { return f.limit(0) }
func (f Form) to() int   { return f.limit(1) }

func (f Form) limit(i int) int {
	_, r, ok := strings.Cut(f.Ref, "@")
	if !ok {
		return -1
	}
	n, _ := strconv.Atoi(strings.Split(r, "-")[i])
	return n
}

var (
	inputTag = regexp.MustCompile(
		`(?i)(^|[-.])(input|select|textarea)$|(input|select|textarea|checkbox|textfield|datepicker|` +
			`editor)$|^Field$|^Form\.Control$`)
	formTag = regexp.MustCompile(`(?i)^(form|x-form|form\.root|[a-z.]*form)$`)
	spread  = regexp.MustCompile(
		`\{\s*\.\.\.\s*\w*\.?(?:register|getFieldProps|getInputProps)\(\s*['"]([\w.]+)['"]\s*(,)?`)
	formObj   = regexp.MustCompile(`^(\w+)$`)
	optionTag = regexp.MustCompile(`(?s)<option\b[^>]*>(.*?)</option>`)
	labelTag  = regexp.MustCompile(`(?s)<label\b([^>]*)>(.*?)</label>`)
	buttonTag = regexp.MustCompile(`(?s)<(?:button|[A-Za-z\-]*[bB]utton)\b([^>]*)>(.*?)</`)
	rubyForm  = regexp.MustCompile(
		`(?s)<%=?\s*(?:simple_)?form_(?:with|for|tag)\b(.*?)(?:do\s*(?:\|(\w+)\|)?\s*|\{\s*\|(\w+)\|` +
			`\s*)-?%>`)
	rubyField = regexp.MustCompile(
		`(?s)<%=?\s*\w+\.(text_field|email_field|password_field|text_area|rich_text_area|check_box|` +
			`select|collection_select|number_field|date_field|datetime_field|time_field|file_field|` +
			`telephone_field|phone_field|url_field|search_field|radio_button|input|hidden_field|date_select|` +
			`datetime_select|color_field)\(?\s*:(\w+)(.*?)%>`)
	rubyTag = regexp.MustCompile(
		`(?s)<%=?\s*(text_field|email_field|password_field|text_area|check_box|select|number_field|` +
			`date_field|file_field|search_field)_tag\(?\s*[:'"](\w+)(.*?)%>`)
	rubyLabel = regexp.MustCompile(`\.label\(?\s*:(\w+)\s*,\s*["']([^"']+)`)
	rubySend  = regexp.MustCompile(`\.(?:submit|button)\(?\s*["']([^"']+)`)
	rubyModel = regexp.MustCompile(`(?:model:\s*(?:\[[^\]]*,\s*)?@?|form_for\(?\s*|^\(?\s*@|scope:\s*:|for\(?:)(\w+)`)
	rubyURL   = regexp.MustCompile(`url:\s*([\w]+_(?:path|url)|["'][^"']+["'])`)
)

// ownForms reads the forms of one template. Fields outside any form, as in many client apps, make a form without
// action.
func (t *tree) ownForms(f *file) []Form { return t.checkedBy(f, t.ownFormsAt(f, 0)) }

func (t *tree) ownFormsAt(f *file, depth int) []Form {
	if f.ext == ".erb" {
		if out := rubyForms(f); len(out) > 0 {
			return out
		}
	}
	labels := labelsOf(f.text)
	s := formSet{loose: Form{Ref: f.ref(0)}}
	for _, x := range tags(f.text) {
		if formTag.MatchString(x.name) && !strings.Contains(strings.ToLower(x.name), "field") {
			s.out = append(s.out, newForm(f, x))
			continue
		}
		if in := t.bladeComponent(f, x, depth); len(in) > 0 {
			s.addComponent(in, x.off)
			continue
		}
		if fd, ok := fieldOf(f, x, labels); ok {
			s.addField(x, fd)
		}
	}
	if len(s.loose.Fields) > 0 {
		s.out = append(s.out, s.loose)
	}
	return append(s.out, s.whole...)
}

// formSet gathers the forms of one template while its tags are read.
type formSet struct {
	out   []Form
	whole []Form // whole are the forms that a component brings complete.
	loose Form   // loose has the fields that are outside any form.
}

// open is the last form when the offset is still inside it, and nil otherwise.
func (s *formSet) open(off int) *Form {
	if n := len(s.out) - 1; n >= 0 && off < s.out[n].to() {
		return &s.out[n]
	}
	return nil
}

func (s *formSet) addComponent(in []Form, off int) {
	for _, y := range in {
		in := s.open(off)
		switch {
		case y.Action != "" || y.Method != "":
			y.Ref, _, _ = strings.Cut(y.Ref, "@")
			s.whole = append(s.whole, y)
		case in != nil:
			in.Fields = mergeFields(in.Fields, y.Fields)
		default:
			s.loose.Fields = mergeFields(s.loose.Fields, y.Fields)
		}
	}
}

// addField puts a field in the form where it is; the hidden field _method of a form says its real method.
func (s *formSet) addField(x tag, fd Field) {
	if in := s.open(x.off); in != nil {
		if fd.Name == "_method" {
			in.Method = strings.ToUpper(x.attrs["value"])
		} else if fd.Type != "hidden" {
			in.Fields = mergeFields(in.Fields, []Field{fd})
		}
		return
	}
	if fd.Type != "hidden" {
		s.loose.Fields = mergeFields(s.loose.Fields, []Field{fd})
	}
}

var (
	bladeMethod = regexp.MustCompile(`@method\(\s*['"](\w+)|method_field\(\s*['"](\w+)`)
	methodQuery = regexp.MustCompile(`_method=(\w+)`)
)

func newForm(f *file, x tag) Form {
	end := strings.Index(f.text[x.end:], "</"+x.name)
	if end < 0 {
		end = len(f.text) - x.end
	}
	body := f.text[x.end : x.end+end]
	out := Form{Method: strings.ToUpper(x.attrs["method"]), Ref: f.ref(x.off) + "@" + strconv.Itoa(x.off) + "-" +
		strconv.Itoa(x.end+end)}
	for _, a := range []string{"action", "th:action", ":action"} {
		out.Action = cmpOr(out.Action, x.attrs[a])
	}
	if m := bladeMethod.FindStringSubmatch(body); m != nil {
		out.Method = strings.ToUpper(m[1] + m[2])
	} else if m := methodQuery.FindStringSubmatch(out.Action); m != nil {
		out.Method = strings.ToUpper(m[1])
	}
	for _, m := range buttonTag.FindAllStringSubmatch(body, -1) {
		if s := text(m[2]); s != "" && !strings.Contains(m[1], `type="button"`) {
			out.Submit = s
		}
	}
	return out
}

// labelsOf returns the text of each label by the ID or the name of its field.
func labelsOf(s string) map[string]string {
	out := map[string]string{}
	for _, m := range labelTag.FindAllStringSubmatch(s, -1) {
		label := text(optionTag.ReplaceAllString(m[2], ""))
		if label == "" {
			continue
		}
		a := attributes(m[1], masked(m[1]))
		if k := cmpOr(a["for"], a["htmlfor"]); k != "" {
			out[k] = label
		}
		for _, x := range tags(m[2]) {
			if n := cmpOr(x.attrs["name"], x.attrs["id"]); n != "" {
				out[n] = label
			}
		}
	}
	return out
}

func fieldName(x tag, raw string) string {
	for _, k := range []string{"name", "th:name", "formcontrolname", "th:field", "v-model", "wire:model",
		"wire:model.defer",
		"wire:model.live", "[(ngmodel)]", "bind:value", "data-field", "path"} {
		v := strings.Trim(x.attrs[k], "{}*$ '\"")
		if v == "" {
			continue
		}
		if k == "name" || k == "th:name" || k == "formcontrolname" || k == "path" {
			if varying.MatchString(x.attrs[k]) {
				continue
			}
			return v
		}
		if m := formObj.FindStringSubmatch(v[strings.LastIndexByte(v, '.')+1:]); m != nil {
			return m[1]
		}
	}
	if m := spread.FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	if n := x.attrs["id"]; n != "" && !varying.MatchString(n) && (x.attrs["onchange"] != "" || x.attrs["value"] != "") {
		return n
	}
	return ""
}

func fieldOf(f *file, x tag, labels map[string]string) (Field, bool) {
	if !inputTag.MatchString(x.name) {
		return Field{}, false
	}
	raw := f.text[x.off:x.end]
	name := fieldName(x, raw)
	kind := strings.ToLower(x.attrs["type"])
	if notAField(name, kind) {
		return Field{}, false
	}
	kind = fieldKind(x, kind)
	fd := Field{Name: name, Type: kind, Ref: f.ref(x.off)}
	for _, s := range []string{x.attrs["label"], labels[x.attrs["id"]], labels[name], x.attrs["aria-label"],
		x.attrs["placeholder"], x.attrs["th:placeholder"]} {
		if fd.Label == "" && s != "" {
			fd.Label = text(s)
		}
	}
	if kind == "select" {
		fd.Options = optionsOf(f.text, x)
	}
	fd.Rules = htmlRules(x, kind, fd.Ref)
	if kind == "select" {
		if v := fixedValues(f.text, x); v != "" {
			fd.Rules = append(fd.Rules, Rule{Type: "in", Value: v, Ref: fd.Ref})
		}
	}
	if m := spread.FindStringSubmatchIndex(raw); m != nil && m[4] >= 0 {
		fd.Rules = mergeRules(fd.Rules, registerRules(raw[m[5]:], fd.Ref))
	}
	return fd, true
}

// notAField tells what looks like an input and asks nothing: buttons, tokens and inputs without a name.
func notAField(name, kind string) bool {
	return name == "" || strings.Trim(name, "0123456789") == "" || kind == "submit" || kind == "button" ||
		kind == "reset" || kind == "image" ||
		strings.HasPrefix(name, "csrf")
}

// fieldKind completes the type of an input with what its tag says.
func fieldKind(x tag, kind string) string {
	low := strings.ToLower(x.name)
	if _, off := x.attrs["hidden"]; off || (kind != "file" && slices.Contains(strings.Fields(x.attrs["class"]),
		"hidden")) {
		kind = "hidden"
	}
	switch {
	case kind == "hidden":
	case strings.HasSuffix(low, "select"):
		kind = "select"
	case strings.HasSuffix(low, "textarea"), strings.HasSuffix(low, "editor"):
		kind = "textarea"
	case strings.HasSuffix(low, "checkbox"):
		kind = "checkbox"
	case kind == "" || varying.MatchString(kind):
		kind = "text"
	}
	return kind
}

// optionsOf are the texts of the options written inside a list.
func optionsOf(s string, x tag) []string {
	e := strings.Index(s[x.end:], "</"+x.name)
	if e <= 0 {
		return nil
	}
	var out []string
	for _, m := range optionTag.FindAllStringSubmatch(s[x.end:x.end+e], -1) {
		if t := text(m[1]); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func htmlRules(x tag, kind, ref string) []Rule {
	var out []Rule
	if v, ok := x.attrs["required"]; ok && v != "{false}" {
		out = append(out, Rule{Type: "required", Ref: ref})
	}
	if kind == "email" || kind == "url" {
		out = append(out, Rule{Type: kind, Ref: ref})
	}
	for _, k := range [][2]string{{"minlength", "minLength"}, {"maxlength", "maxLength"}, {"min", "min"}, {"max",
		"max"},
		{"pattern", "pattern"}, {"accept", "accept"}} {
		if v := unbrace(x.attrs[k[0]]); v != "" && !varying.MatchString(v) {
			out = append(out, Rule{Type: k[1], Value: v, Ref: ref})
		}
	}
	return out
}

// unbrace takes the value out of the braces of JSX, and leaves {{ x }} as it is.
func unbrace(s string) string {
	if strings.HasPrefix(s, "{") && !strings.HasPrefix(s, "{{") && strings.HasSuffix(s, "}") {
		s = s[1 : len(s)-1]
	}
	return s
}

// registerRules reads the options of react-hook-form:
// { required: "Name is required", minLength: { value: 3, message } }.
func registerRules(s, ref string) []Rule {
	i := strings.IndexByte(s, '{')
	if i < 0 {
		return nil
	}
	kw, _ := named(split(inside(s, i)))
	var out []Rule
	for _, k := range []string{"required", "minLength", "maxLength", "min", "max", "pattern"} {
		v, ok := kw[k]
		if !ok || v == "false" {
			continue
		}
		r := Rule{Type: k, Ref: ref}
		if strings.HasPrefix(v, "{") {
			in, _ := named(split(inside(v, 0)))
			r.Message, _ = str(in["message"])
			v = in["value"]
		} else if m, ok := str(v); ok {
			r.Message = m
		}
		if k != "required" {
			r.Value = v
		}
		out = append(out, r)
	}
	return out
}

var optionValue = regexp.MustCompile(`<option\b([^>]*)>([^<]*)`)

// fixedValues returns the values of a list when all of them are written in the template.
func fixedValues(s string, x tag) string {
	e := strings.Index(s[x.end:], "</"+x.name)
	if e < 0 {
		return ""
	}
	body := s[x.end : x.end+e]
	if strings.Contains(body, ".map(") || strings.Contains(body, "v-for") || strings.Contains(body, "th:each") {
		return ""
	}
	var out []string
	for _, m := range optionValue.FindAllStringSubmatch(body, -1) {
		a := attributes(m[1], masked(m[1]))
		v, has := a["value"]
		if !has {
			v = strings.TrimSpace(m[2])
		}
		if varying.MatchString(v) {
			return ""
		}
		if v != "" && v != "true" {
			out = append(out, v)
		}
	}
	return strings.Join(out, ",")
}
