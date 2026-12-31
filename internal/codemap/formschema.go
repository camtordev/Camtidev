package codemap

import (
	"regexp"
	"strings"
)

// formSchema matches how a form of a client application names the schema that checks it: useForm({ resolver:
// zodResolver(schema) }), <Form validationSchema={schema}> of Formik or :validation-schema="schema" of VeeValidate.
var formSchema = regexp.MustCompile(
	`(?:\w+Resolver|toTypedSchema|toFormikValidationSchema)\(\s*(\w+)|validation-?[sS]chema\s*[=:]\s*[{"]?\s*(\w+)`)

// checkedBy adds to the forms of a client component the rules of the schemas that it names. A schema belongs to a form
// when it has all its fields or, with a single schema and a single form, always.
func (t *tree) checkedBy(f *file, forms []Form) []Form {
	var schemas [][]Field
	seen := map[string]bool{}
	for _, m := range formSchema.FindAllStringSubmatch(f.text, -1) {
		name := m[1] + m[2]
		if seen[name] {
			continue
		}
		seen[name] = true
		if fields := t.schemaNamed(f, name); len(fields) > 0 {
			schemas = append(schemas, fields)
		}
	}
	for i := range forms {
		for _, s := range schemas {
			if len(forms) == 1 && len(schemas) == 1 || covers(s, forms[i].Fields) {
				addRules(forms[i].Fields, s)
				break
			}
		}
	}
	return forms
}

// schemaNamed returns the fields of the schema with this name, of the file or of the one that it imports.
func (t *tree) schemaNamed(f *file, name string) []Field {
	g, orig := t.jsFrom(f, name)
	if g == nil {
		g, orig = f, name
	}
	at := 0
	if orig != "" {
		assigned := regexp.MustCompile(`\b` + regexp.QuoteMeta(orig) + `\s*(?::[^=\n]+)?=`)
		if m := assigned.FindStringIndex(g.text); m != nil {
			at = m[1]
		} else if g == f {
			return nil
		}
	}
	h := schemaHead.FindStringIndex(g.text[at:])
	if h == nil {
		return nil
	}
	return schemaFields(g, at+h[1]-1)
}

func covers(schema, fields []Field) bool {
	if len(fields) == 0 {
		return false
	}
	for _, f := range fields {
		if fieldNamed(schema, f.Name) == nil {
			return false
		}
	}
	return true
}

func fieldNamed(fields []Field, name string) *Field {
	for i := range fields {
		if strings.EqualFold(fields[i].Name, name) {
			return &fields[i]
		}
	}
	return nil
}

// addRules gives to each field the rules of the schema for it that it does not have yet.
func addRules(fields, schema []Field) {
	for i := range fields {
		s := fieldNamed(schema, fields[i].Name)
		if s == nil {
			continue
		}
		for _, r := range s.Rules {
			has := false
			for _, x := range fields[i].Rules {
				has = has || x.Type == r.Type
			}
			if !has {
				fields[i].Rules = append(fields[i].Rules, r)
			}
		}
	}
}
