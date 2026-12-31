package codemap

import (
	"regexp"
	"slices"
	"strings"
)

// maxFollow is how many calls inside calls are followed to know whether a function writes, and maxSame how many
// functions with one name are looked at: with more, the name says nothing about which one is called.
const (
	maxFollow = 3
	maxSame   = 4
)

var (
	// funcStart matches the beginning of a function, with its name.
	funcStart = regexp.MustCompile(`(?m)\bfunction\s+&?(\w+)\s*\(|^[ \t]*(?:async\s+)?def\s+(?:self\.)?(\w+[?!]?)|` +
		`\b(?:const|let|var)\s+(\w+)\s*(?::[^=\n]+)?=\s*(?:async\s*)?` +
		`(?:function\b|\([^)\n]*\)\s*(?::[^=\n]+)?=>|\w+\s*=>)|` +
		`(?:exports\.|^[ \t]*(?:static\s+|async\s+)+)(\w+)\s*(?:=|\([^)\n]*\)\s*\{)|` +
		`^[ \t]*(?:public|private|protected)\s+(?:static\s+)?[\w<>\[\], ?]+\s(\w+)\s*\([^)]*\)\s*` +
		`(?:throws\s+[\w, ]+)?\{`)
	calledName = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\(`)
	// ownCall ends right before the name of a function of the project: a bare name, or one of the same class. In
	// page.render() nobody knows whose function render is, and following it leads to a library with that name.
	ownCall  = regexp.MustCompile(`(?:^|[^.\w>:$]|\.\.\.|\b(?:this|self|cls|static)(?:\.|->|::))$`)
	declares = regexp.MustCompile(`\b(?:function|def|fn|new|class)\s+&?$`)
	// writeSQL matches an order of SQL that writes, also when the name of its table is added later.
	writeSQL = regexp.MustCompile(`(?i)["'\x60(\s](?:insert\s+(?:ignore\s+)?into|` +
		`delete\s+from|replace\s+into|truncate\s+table)` +
		`\b|["'\x60]\s*update\s+[^;]*?\bset\b`)
	// reaches matches what a function uses to reach something outside of it.
	reaches = regexp.MustCompile(`(?i)query|exec|prepare|commit|\bdb\b|\$db|conn|save|write|unlink|session|` +
		`fetch|axios|http|redis|cache|::|repository|\.objects`)
)

// functions are the functions of the code by name.
func (t *tree) functions() map[string][]string {
	if t.funcs != nil {
		return t.funcs
	}
	t.funcs = map[string][]string{}
	for _, p := range t.paths {
		f := t.files[p]
		if f.ext == ".html" || f.ext == ".css" || f.ext == ".json" {
			continue
		}
		for _, m := range funcStart.FindAllStringSubmatchIndex(f.text, -1) {
			if name := firstGroup(f.text, m); name != "" {
				t.funcs[name] = append(t.funcs[name], bodyFrom(f.text, m[0], f.ext))
			}
		}
	}
	return t.funcs
}

// firstGroup is the text of the first group of a match that has one.
func firstGroup(s string, m []int) string {
	for g := 2; g+1 < len(m); g += 2 {
		if m[g] >= 0 {
			return s[m[g]:m[g+1]]
		}
	}
	return ""
}

// bodyFrom is the text of the function that begins at i.
func bodyFrom(s string, i int, ext string) string {
	switch ext {
	case ".py", ".rb":
		lines := strings.SplitAfterN(s[i:], "\n", 400)
		n := 1
		for in := indent(lines[0]); n < len(lines); n++ {
			if strings.TrimSpace(lines[n]) != "" && indent(lines[n]) <= in {
				break
			}
		}
		return strings.Join(lines[:n], "")
	}
	open := strings.IndexByte(s[i:], '{')
	line := strings.IndexByte(s[i:], '\n')
	if open < 0 || line >= 0 && open > line+200 {
		return s[i : i+max(line, 0)]
	}
	if end := closing(s, i+open); end > 0 {
		return s[i : end+1]
	}
	return s[i:min(len(s), i+maxSpan)]
}

// onlyReads reports whether a piece of code changes nothing, following the functions of the project that it calls. A
// call whose name says that it changes something is believed unless its function is there and reaches nothing.
func (t *tree) onlyReads(body string) bool { return t.reads(body, maxFollow, map[string]bool{}) }

func (t *tree) reads(body string, depth int, within map[string]bool) bool {
	if len(effects(body)) > 0 || writeSQL.MatchString(body) {
		return false
	}
	funcs := t.functions()
	for _, m := range calledName.FindAllStringSubmatchIndex(body, -1) {
		name, before := body[m[2]:m[3]], body[max(0, m[2]-12):m[2]]
		if within[name] || declares.MatchString(before) || isMethod(body, m[1]-1) {
			continue
		}
		found := funcs[name]
		if ownOrder.MatchString(name + "(") {
			if len(found) == 0 || !t.harmless(found) {
				return false
			}
			continue
		}
		if depth == 0 || len(found) == 0 || len(found) > maxSame || !ownCall.MatchString(before) {
			continue
		}
		within[name] = true
		if slices.ContainsFunc(found, func(f string) bool { return !t.reads(f, depth-1, within) }) {
			return false
		}
	}
	return true
}

// isMethod reports whether the name before the bracket at i is the one of a method that is being
// written, as store() {}.
func isMethod(s string, i int) bool {
	end := closing(s, i)
	return end > 0 && strings.HasPrefix(strings.TrimLeft(s[end+1:], " \t\n"), "{")
}

// harmless reports whether functions with the name of an order only work with what they are given,
// as remove_junk(text) does.
func (t *tree) harmless(bodies []string) bool {
	for _, b := range bodies {
		if len(effects(b)) > 0 || reaches.MatchString(b) {
			return false
		}
	}
	return true
}
