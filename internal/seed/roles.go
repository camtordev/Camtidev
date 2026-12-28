package seed

import (
	"bytes"
	"cmp"
	"context"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// roleWord matches a text that the code gives to a role or compares it with: user.role === 'ADMIN', 'role' => "admin".
// A type is of many other things, so it only counts in a comparison.
var roleWord = regexp.MustCompile(`(?i)(?:(?:role|rol|user_?type)s?['"\])]*\s*(?:[!=]={1,2}|=>?|:|,)|` +
	`(?:type|tipo|level)['"\])]*\s*[!=]={1,2})\s*['"]([a-z][a-z _-]{1,30})['"]`)

// onlyRole is roleWord without the names that are of other things too, and pageRole the roles of the parts of a page in
// HTML: role="button".
var (
	onlyRole = regexp.MustCompile(`(?i)(?:\brole|\brol|user_?(?:type|role))s?['"\])]*\s*(?:[!=]={1,2}|=>?|:)\s*` +
		`['"]([a-z][a-z _-]{1,30})['"]`)
	pageRole = regexp.MustCompile(`(?i)^(?:alert(?:dialog)?|application|article|banner|button|cell|checkbox|column|` +
		`columnheader|combobox|complementary|contentinfo|definition|dialog|directory|document|feed|figure|form|grid|` +
		`gridcell|group|heading|img|image|link|list|listbox|listitem|log|main|marquee|math|menu|menubar|menuitem\w*|` +
		`navigation|none|note|option|presentation|progressbar|radio|radiogroup|region|row|rowgroup|rowheader|` +
		`scrollbar|search|searchbox|separator|slider|spinbutton|status|switch|tab|table|tablist|tabpanel|term|` +
		`textbox|timer|toolbar|tooltip|tree|treegrid|treeitem|text|string|select|assistant|system)$`)
)

// roleWords returns the texts of roleWord in the code at dir, the most used first.
func roleWords(dir string) []string { return wordsOf(dir, roleWord) }

// roleNames returns the names of the roles in the code at dir, the most used first.
func roleNames(dir string) []string {
	return slices.DeleteFunc(wordsOf(dir, onlyRole), func(w string) bool { return pageRole.MatchString(w) })
}

// quoted matches a short text of the code that may be the name of a role.
var quoted = regexp.MustCompile(`['"]([A-Za-z][A-Za-z_ -]{1,30})['"]`)

// maxSpellings is how many ways to write a role are tried.
const maxSpellings = 4

// roleSpellings returns the ways in which the code at dir writes a role, the most used first, with the prefix that
// Spring adds by itself to the name in hasRole.
func roleSpellings(dir, role string) []string {
	words := slices.DeleteFunc(wordsOf(dir, quoted), func(w string) bool { return !synth.Spelled(w, role) })
	spring := false
	eachSource(dir, func(ext string, read func() []byte) {
		spring = spring || ext == ".java" && bytes.Contains(read(), []byte("hasRole("))
	})
	if name := "ROLE_" + strings.ToUpper(role); spring && role != "" {
		words = append([]string{name}, slices.DeleteFunc(words, func(w string) bool { return w == name })...)
	}
	return words[:min(len(words), maxSpellings)]
}

func wordsOf(dir string, word *regexp.Regexp) []string {
	times := map[string]int{}
	eachSource(dir, func(ext string, read func() []byte) {
		if !slices.Contains([]string{".js", ".ts", ".php", ".py", ".rb", ".java", ".ejs", ".html"}, ext) {
			return
		}
		for _, m := range word.FindAllSubmatch(read(), -1) {
			times[string(m[1])]++
		}
	})
	return slices.SortedFunc(maps.Keys(times), func(a, b string) int {
		return cmp.Or(times[b]-times[a], strings.Compare(a, b))
	})
}

// giveRole gives its role to a test user that was created, when the roles are in tables that Bunji filled. A failure is
// a warning: the user can sign in anyway.
func (p *Preparer) giveRole(ctx context.Context, in Input, rep *Report, u UserRecord) {
	if rep.Synthetic == nil || u.Role == "" ||
		!slices.ContainsFunc(rep.Synthetic.Tables, func(t synth.TableReport) bool { return !t.Skipped }) {
		return
	}
	cfg, ok := filledDatabase(ctx, in, rep)
	if !ok {
		return
	}
	if err := synth.GiveRole(ctx, cfg, rep.Synthetic.Tables,
		synth.User{Login: u.Login, Role: u.Role, Model: userModel(in.SrcDir)}); err != nil {
		p.deps.Logger.WarnContext(ctx, "role of a test user not written", "login", u.Login, "error", err)
		rep.Warnings = append(rep.Warnings, "the role "+u.Role+" was not given to "+u.Login+": "+err.Error())
	}
}

// userModel returns the class of the users of a Laravel application, or "".
func userModel(dir string) string {
	for file, class := range map[string]string{"app/Models/User.php": `App\Models\User`, "app/User.php": `App\User`} {
		if exists(filepath.Join(dir, filepath.FromSlash(file))) {
			return class
		}
	}
	return ""
}
