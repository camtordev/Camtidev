package codemap

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	sqlTable = regexp.MustCompile(
		"(?i)create\\s+table\\s+(?:if\\s+not\\s+exists\\s+)?(?:[\\w\"`]+\\.)?[\"`]?(\\w+)[\"`]?\\s*\\(")
	sqlColumn = regexp.MustCompile("^[\"`]?(\\w+)[\"`]?\\s+(\\w+)(?:\\s+varying)?\\s*(?:\\((\\d+)\\))?")
	sqlUnique = regexp.MustCompile("(?i)^(?:constraint\\s+\\S+\\s+)?unique(?:\\s+(?:key|" +
		"index))?[^(]*\\(\\s*[\"`]?(\\w+)[\"`]?\\s*\\)")
	sqlIndex = regexp.MustCompile(
		"(?i)create\\s+unique\\s+index\\s+\\S+\\s+on\\s+(?:[\\w\"`]+\\.)?[\"`]?(\\w+)[\"`]?\\s*\\(\\s*" +
			"[\"`]?(\\w+)[\"`]?\\s*\\)")
	sqlEnum     = regexp.MustCompile(`(?i)(?:\benum\s*|\bin\s*)(\([^)]*\))`)
	phpTable    = regexp.MustCompile(`Schema::(?:create|table)\(\s*['"](\w+)['"]`)
	phpColumn   = regexp.MustCompile(`\$table->(\w+)\(\s*['"](\w+)['"]([^;]*);`)
	rubyTable   = regexp.MustCompile(`(?s)create_table\s+"(\w+)"(.*?)\n\s*end\b`)
	rubyColumn  = regexp.MustCompile(`(?m)^\s*t\.(\w+)\s+"(\w+)"([^\n]*)`)
	rubyUnique  = regexp.MustCompile(`\["(\w+)"\][^\n]*unique:\s*true`)
	alchemy     = regexp.MustCompile(`(?m)^[ \t]+(\w+)[^=\n]*=[ \t]*(?:\w+\.)?(?:Column|mapped_column)\(`)
	alchemyLen  = regexp.MustCompile(`String\(\s*(?:length=)?(\d+)`)
	prismaModel = regexp.MustCompile(`(?ms)^model\s+(\w+)\s*\{(.*?)^\}`)
	prismaField = regexp.MustCompile(`(?m)^\s*(\w+)\s+\w+[^\n]*`)
	jpaEntity   = regexp.MustCompile(`@Entity\b`)
	jpaLength   = regexp.MustCompile(`length\s*=\s*(\d+)`)
	sessionAdd  = regexp.MustCompile(`session\.add\(\s*(\w+)`)
)

// database is the structure of the tables that the code declares, by the name of the table in singular. It keeps only
// what an input cannot break: length, uniqueness and allowed values. A column that is not null can still get an empty
// text, so it does not say that the screen asks for the field.
type database map[string][]Field

func tableName(s string) string {
	return singular(strings.ToLower(strings.ReplaceAll(s, "_", "")))
}

func (d database) add(table, column string, rules []Rule) {
	if len(rules) > 0 {
		k := tableName(table)
		d[k] = mergeFields(d[k], []Field{{Name: column, Ref: rules[0].Ref, Rules: rules}})
	}
}

func columnRules(length string, unique bool, values []string, ref string) []Rule {
	var out []Rule
	if length != "" {
		out = append(out, Rule{Type: "maxLength", Value: length, Ref: ref})
	}
	if unique {
		out = append(out, Rule{Type: "unique", Ref: ref})
	}
	if len(values) > 0 {
		out = append(out, Rule{Type: "in", Value: strings.Join(values, ","), Ref: ref})
	}
	return out
}

func (t *tree) database() database {
	d := database{}
	for _, f := range t.with(".sql") {
		d.sql(f)
	}
	for _, f := range t.with(".php") {
		d.laravel(f)
	}
	for _, f := range t.with(".prisma") {
		d.prisma(f)
	}
	for _, f := range t.with(".java", ".kt") {
		d.jpa(f)
	}
	if f := t.find("", "db/schema.rb"); f != nil {
		d.rails(f)
	}
	for _, list := range t.py {
		for _, c := range list {
			if c.kind == "class" {
				d.alchemy(c)
			}
		}
	}
	return d
}

func (d database) sql(f *file) {
	for _, m := range sqlTable.FindAllStringSubmatchIndex(f.text, -1) {
		table, ref := f.text[m[2]:m[3]], f.ref(m[0])
		for _, c := range split(inside(f.text, m[1]-1)) {
			if u := sqlUnique.FindStringSubmatch(c); u != nil {
				d.add(table, u[1], columnRules("", true, nil, ref))
				continue
			}
			x := sqlColumn.FindStringSubmatch(c)
			if x == nil {
				continue
			}
			length, low := "", strings.ToLower(c)
			if strings.Contains(strings.ToLower(x[2]), "char") {
				length = x[3]
			}
			var values []string
			if e := sqlEnum.FindStringSubmatch(c); e != nil {
				values = strs(e[1])
			}
			d.add(table, x[1], columnRules(length, strings.Contains(low, " unique"), values, ref))
		}
	}
	for _, m := range sqlIndex.FindAllStringSubmatchIndex(f.text, -1) {
		d.add(f.text[m[2]:m[3]], f.text[m[4]:m[5]], columnRules("", true, nil, f.ref(m[0])))
	}
}

func (d database) laravel(f *file) {
	for _, m := range phpTable.FindAllStringSubmatchIndex(f.text, -1) {
		open := m[0] + strings.IndexByte(f.text[m[0]:], '(')
		body := inside(f.text, open)
		for _, c := range phpColumn.FindAllStringSubmatchIndex(body, -1) {
			kind, rest := body[c[2]:c[3]], body[c[6]:c[7]]
			length, values := "", []string(nil)
			if x := regexp.MustCompile(`^\s*,\s*(\d+)`).FindStringSubmatch(rest); x != nil && kind == "string" {
				length = x[1]
			}
			if kind == "enum" {
				values = strs(rest)
			}
			d.add(f.text[m[2]:m[3]], body[c[4]:c[5]],
				columnRules(length, kind == "unique" || strings.Contains(rest, "->unique("), values, f.ref(open+1+
					c[0])))
		}
	}
}

func (d database) rails(f *file) {
	for _, m := range rubyTable.FindAllStringSubmatchIndex(f.text, -1) {
		table, body := f.text[m[2]:m[3]], f.text[m[4]:m[5]]
		for _, c := range rubyColumn.FindAllStringSubmatchIndex(body, -1) {
			if l := regexp.MustCompile(`limit: (\d+)`).FindStringSubmatch(body[c[6]:c[7]]); l != nil &&
				body[c[2]:c[3]] == "string" {
				d.add(table, body[c[4]:c[5]], columnRules(l[1], false, nil, f.ref(m[4]+c[0])))
			}
		}
		for _, c := range rubyUnique.FindAllStringSubmatchIndex(body, -1) {
			d.add(table, body[c[2]:c[3]], columnRules("", true, nil, f.ref(m[4]+c[0])))
		}
	}
}

func (d database) alchemy(c *pyDef) {
	for _, m := range alchemy.FindAllStringSubmatchIndex(c.body, -1) {
		args, length := inside(c.body, m[1]-1), ""
		if l := alchemyLen.FindStringSubmatch(args); l != nil {
			length = l[1]
		}
		unique := regexp.MustCompile(`unique\s*=\s*True`).MatchString(args)
		d.add(c.name, c.body[m[2]:m[3]], columnRules(length, unique, nil, c.file.ref(c.start+m[2])))
	}
}

func (d database) prisma(f *file) {
	for _, m := range prismaModel.FindAllStringSubmatchIndex(f.text, -1) {
		body := f.text[m[4]:m[5]]
		for _, c := range prismaField.FindAllStringSubmatchIndex(body, -1) {
			length := ""
			if l := regexp.MustCompile(`Char\((\d+)\)`).FindStringSubmatch(body[c[0]:c[1]]); l != nil {
				length = l[1]
			}
			d.add(f.text[m[2]:m[3]], body[c[2]:c[3]],
				columnRules(length, strings.Contains(body[c[0]:c[1]], "@unique"), nil, f.ref(m[4]+c[2])))
		}
	}
}

func (d database) jpa(f *file) {
	c := javaClass.FindStringSubmatchIndex(f.text)
	if c == nil || !jpaEntity.MatchString(f.text[:c[0]]) {
		return
	}
	body, at := f.text[c[1]:], 0
	for _, m := range javaField.FindAllStringSubmatchIndex(body, -1) {
		notes := body[at:max(at, m[4])]
		at = m[1]
		length := ""
		if l := jpaLength.FindStringSubmatch(notes); l != nil {
			length = l[1]
		}
		d.add(f.text[c[2]:c[3]], body[m[4]:m[5]],
			columnRules(length, regexp.MustCompile(`unique\s*=\s*true`).MatchString(notes), nil, f.ref(c[1]+m[4])))
	}
}

// demand adds to the fields of a request the limits of the tables that it writes.
func (d database) demand(r *Route) {
	for _, e := range r.Effects {
		verb, name, _ := strings.Cut(e, " ")
		if verb != "create" && verb != "update" && verb != "save" {
			continue
		}
		for _, c := range d[tableName(path.Base(name))] {
			c.Type = "model:" // The table says how the field is, and not that the screen asks for it.
			r.Fields = mergeFields(slices.Clone(r.Fields), []Field{c})
		}
	}
}
