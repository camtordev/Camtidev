package codemap

import (
	"path"
	"regexp"
	"strconv"
	"strings"
)

var rubyTypes = map[string]string{"text_area": "textarea", "rich_text_area": "textarea", "check_box": "checkbox",
	"select": "select", "collection_select": "select", "telephone_field": "tel", "phone_field": "tel",
	"radio_button": "radio",
	"input":        "text", "date_select": "date", "datetime_select": "datetime-local",
	"datetime_field": "datetime-local"}

// rubyForms reads form_with, form_for and simple_form_for.
func rubyForms(f *file) []Form {
	var out []Form
	labels := map[string]string{}
	for _, m := range rubyLabel.FindAllStringSubmatch(f.text, -1) {
		labels[m[1]] = m[2]
	}
	starts := rubyForm.FindAllStringSubmatchIndex(f.text, -1)
	for i, m := range starts {
		end := len(f.text)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		head, body := f.text[m[2]:m[3]], f.text[m[1]:end]
		x := Form{Method: "POST", Ref: f.ref(m[0]) + "@" + strconv.Itoa(m[0]) + "-" + strconv.Itoa(end)}
		model := ""
		if s := rubyModel.FindStringSubmatch(head); s != nil && s[1] != "url" {
			model = s[1]
		}
		if s := rubyURL.FindStringSubmatch(head); s != nil {
			x.Action = strings.Trim(s[1], `"'`)
		} else if model != "" {
			x.Action = "model:" + model
		}
		if s := regexp.MustCompile(`method:\s*:(\w+)`).FindStringSubmatch(head); s != nil {
			x.Method = strings.ToUpper(s[1])
		}
		if s := rubySend.FindStringSubmatch(body); s != nil {
			x.Submit = s[1]
		}
		x.Fields = rubyFields(f, body, m[1], model, labels)
		out = append(out, x)
	}
	return out
}

func rubyFields(f *file, body string, at int, model string, labels map[string]string) []Field {
	var out []Field
	for n, re := range []*regexp.Regexp{rubyField, rubyTag} {
		for _, m := range re.FindAllStringSubmatchIndex(body, -1) {
			kind, name, rest := body[m[2]:m[3]], body[m[4]:m[5]], body[m[6]:m[7]]
			if kind == "hidden_field" || strings.Contains(rest, "type: :hidden") {
				continue
			}
			fd := Field{Name: name, Ref: f.ref(at + m[0]), Label: labels[name], Type: rubyTypes[kind]}
			if fd.Type == "" {
				fd.Type = strings.TrimSuffix(kind, "_field")
			}
			if model != "" && n == 0 {
				fd.Name = model + "[" + name + "]"
			}
			if strings.Contains(rest, "required: true") {
				fd.Rules = append(fd.Rules, Rule{Type: "required", Ref: fd.Ref})
			}
			if fd.Type == "email" {
				fd.Rules = append(fd.Rules, Rule{Type: "email", Ref: fd.Ref})
			}
			if x := regexp.MustCompile(`(max|min)length: (\d+)`).FindStringSubmatch(rest); x != nil {
				fd.Rules = append(fd.Rules, Rule{Type: x[1] + "Length", Value: x[2], Ref: fd.Ref})
			}
			out = mergeFields(out, []Field{fd})
		}
	}
	return out
}

var (
	pugTag = regexp.MustCompile(`(?m)^([ \t]*)(form|input|textarea|select|button|label|include)([#.][\w\-#.]*)?(\()?`)
)

// pugForms reads the forms of a Pug template, where the indentation takes the place of the closing tags.
func (t *tree) pugForms(f *file, depth int) []Form {
	var out []Form
	labels := map[string]string{}
	loose := Form{Ref: f.ref(0)}
	indent := -1
	for _, m := range pugTag.FindAllStringSubmatchIndex(f.text, -1) {
		name, w, args := f.text[m[4]:m[5]], m[3]-m[2], ""
		end := m[1]
		if m[8] >= 0 {
			args = inside(f.text, m[8])
			end = max(end, closing(f.text, m[8])+1)
		}
		a := pugAttrs(args)
		if indent >= 0 && w <= indent {
			indent = -1
		}
		line, _, _ := strings.Cut(f.text[end:], "\n")
		switch name {
		case "form":
			indent = w
			out = append(out, Form{Action: a["action"], Method: strings.ToUpper(a["method"]), Ref: f.ref(m[4])})
		case "include":
			g := t.files[path.Join(path.Dir(f.path), strings.TrimSpace(strings.TrimSuffix(line, ".pug"))+".pug")]
			if g == nil || g == f || depth > 3 {
				continue
			}
			for _, x := range t.pugForms(g, depth+1) {
				switch {
				case x.Action != "" || x.Method != "":
					out = append(out, x)
				case indent >= 0:
					out[len(out)-1].Fields = mergeFields(out[len(out)-1].Fields, x.Fields)
				default:
					loose.Fields = mergeFields(loose.Fields, x.Fields)
				}
			}
		case "label":
			labels[a["for"]] = text(line)
		case "button":
			if s := text(strings.TrimPrefix(line, ":")); indent >= 0 && s != "" {
				out[len(out)-1].Submit = s
			}
		case "input", "textarea", "select":
			if m[6] >= 0 && strings.HasPrefix(f.text[m[6]:m[7]], "#") {
				a["id"] = strings.TrimPrefix(f.text[m[6]:m[7]], "#")
			}
			fd, ok := fieldOf(f, tag{name: name, attrs: a, off: m[4], end: end}, labels)
			if !ok || fd.Type == "hidden" {
				continue
			}
			target := &loose
			if indent >= 0 {
				target = &out[len(out)-1]
			}
			target.Fields = mergeFields(target.Fields, []Field{fd})
		}
	}
	if len(loose.Fields) > 0 {
		out = append(out, loose)
	}
	return out
}

var pugAttr = regexp.MustCompile("([\\w:@.\\-]+)(?:\\s*!?=\\s*('[^']*'|\"[^\"]*\"|`[^`]*`|[^\\s,]+))?")

func pugAttrs(s string) map[string]string {
	out := map[string]string{}
	for _, m := range pugAttr.FindAllStringSubmatch(s, -1) {
		v, ok := str(m[2])
		if !ok {
			v = cmpOr(m[2], "true")
		}
		out[strings.ToLower(m[1])] = v
	}
	return out
}
