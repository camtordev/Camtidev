package brainmap

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/live"
)

// randomID matches a part of an identifier that changes in every visit: a UUID, a long number in hexadecimal or the
// ones that React and Radix make.
var randomID = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f-]{8,}|` +
	`\b(?:[0-9]+[a-f]|[a-f]+[0-9])[0-9a-f]{7,}\b|:r\w+:|«r\w+»|^radix-`)

// sameFields gives to the fields of a page the names that the code uses. The inputs of React and Vue often have no
// name, only an identifier that can be another one in each visit, and then the same field would be there twice.
//
// It pairs one with one, from the surest to the least sure: the same name, the same name written in another way
// (firstName and first_name) and the same label. A pair that could be another one is not made.
func sameFields(page *live.Page, r *codemap.Route) *live.Page {
	var inCode []codemap.Field
	if r != nil {
		inCode = slices.Clone(r.Fields)
	}
	named := map[string]string{} // the new name of each field of the page
	left := []live.Field{}
	for _, f := range page.Fields {
		if i := slices.IndexFunc(inCode, func(c codemap.Field) bool { return base(c.Name) == base(f.Name) }); i >= 0 {
			inCode = slices.Delete(inCode, i, i+1)
		} else {
			left = append(left, f)
		}
	}
	pair := func(ofApp func(live.Field) string, ofCode func(codemap.Field) string) {
		apps, codes := map[string][]string{}, map[string][]string{}
		for _, f := range left {
			apps[ofApp(f)] = append(apps[ofApp(f)], f.Name)
		}
		for _, c := range inCode {
			codes[ofCode(c)] = append(codes[ofCode(c)], c.Name)
		}
		for k, a := range apps {
			if c := codes[k]; k != "" && len(a) == 1 && len(c) == 1 {
				named[a[0]] = c[0]
				left = slices.DeleteFunc(left, func(f live.Field) bool { return f.Name == a[0] })
				inCode = slices.DeleteFunc(inCode, func(f codemap.Field) bool { return f.Name == c[0] })
			}
		}
	}
	pair(func(f live.Field) string { return letters(base(f.Name)) },
		func(c codemap.Field) string { return letters(base(c.Name)) })
	byLabel := func(f live.Field) string {
		if f.Named {
			return "" // its name is what it sends, so a different one is a different field
		}
		return letters(f.Label)
	}
	pair(byLabel, func(c codemap.Field) string { return letters(c.Label) })
	pair(byLabel, func(c codemap.Field) string { return letters(base(c.Name)) })
	steady(page, left, named)
	return renamed(page, named)
}

// steady names by their label the fields that nobody paired and whose identifier changes in every visit.
func steady(page *live.Page, left []live.Field, named map[string]string) {
	taken := map[string]bool{}
	for _, f := range page.Fields {
		taken[f.Name], taken[named[f.Name]] = true, true
	}
	for _, f := range left {
		if label := letters(f.Label); label != "" && !taken[label] && !f.Named && randomID.MatchString(f.Name) {
			named[f.Name], taken[label] = label, true
		}
	}
}

// letters is a text without what can change in it: capitals, spaces and signs.
func letters(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

// renamed is the page with the new names, in its fields and in what its buttons send. What was seen is not touched.
func renamed(page *live.Page, named map[string]string) *live.Page {
	if len(named) == 0 {
		return page
	}
	out := *page
	out.Fields = slices.Clone(page.Fields)
	for i, f := range out.Fields {
		if n, ok := named[f.Name]; ok {
			out.Fields[i].Name = n
		}
	}
	out.Elements = slices.Clone(page.Elements)
	for i := range out.Elements {
		out.Elements[i].Fills = slices.Clone(out.Elements[i].Fills)
		for j, f := range out.Elements[i].Fills {
			if n, ok := named[f]; ok {
				out.Elements[i].Fills[j] = n
			}
		}
	}
	return &out
}
