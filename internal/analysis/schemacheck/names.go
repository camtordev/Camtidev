package schemacheck

import (
	"slices"
	"strings"
)

// tellApart gives a name of its own to the schemas that several files call the same. Each page of a project may have
// its formSchema: with one name for all, the fields of a page got the rules of the others.
func tellApart(readers []*reader) {
	files := map[string]int{}
	for _, r := range readers {
		for _, scope := range r.scopes {
			files[scope]++
		}
	}
	for _, r := range readers {
		for i, scope := range r.scopes {
			if files[scope] > 1 {
				r.rename(i, scope+"@"+strings.ReplaceAll(r.file.Rel, ".", "_"))
			}
		}
	}
}

// rename changes the name of a schema and of its fields.
func (r *reader) rename(i int, name string) {
	before := "field:" + r.scopes[i] + "."
	r.scopes = slices.Clone(r.scopes)
	r.scopes[i] = name
	for j, c := range r.claims {
		if field, ok := strings.CutPrefix(c.Subject, before); ok {
			r.claims[j].Subject = "field:" + name + "." + field
		}
	}
}
