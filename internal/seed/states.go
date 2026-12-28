package seed

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// stateName is the end of the name of a field that holds one of the few words that the code knows. A type alone is also
// of the inputs of a page and of many other things, so it only counts with its owner.
const stateName = `\w*?(?:status|state|estado|stage|priority|prioridad|visibility)|\w+_?(?:type|tipo|kind|mode|level)`

const stateValue = `['"]([A-Za-z][\w -]{0,29})['"]`

var (
	// ownedState matches account.status == "ACTIVE", $order->status = 'paid' or Order.status == "x".
	ownedState = regexp.MustCompile(`(?i)(\w+)\s*(?:\.|\?\.|->|\[['"])(` + stateName + `|type|kind)(?:['"]\])?` +
		`\s*(?:[!=]={0,2})\s*` + stateValue)
	// looseState matches status="PENDING", 'status' => 'active', status: "open" and where('status', 'active').
	looseState = regexp.MustCompile(`(?i)(?:^|[^\w.>])['"]?(` + stateName + `)['"]?\s*(?:=>|[!=]={0,2}|:|,)\s*` +
		stateValue)
	// stateChoices matches the list of the values of a field, as Django writes it, and choiceValue each one of them.
	stateChoices = regexp.MustCompile(`(?s)\b((?:[A-Z][A-Z_]*?)?(?:STATUS|STATE|STAGE|PRIORITY|VISIBILITY|TYPE|KIND|` +
		`MODE|LEVEL))(?:ES|S)?_?(?:CHOICES|OPTIONS)\s*=\s*[\[(](.{0,900}?)\n?\s*[\])]\s*\n`)
	choiceValue = regexp.MustCompile(`[\[(]\s*['"]([A-Za-z][\w -]{0,29})['"]\s*,`)
	pythonClass = regexp.MustCompile(`(?m)^class (\w+)`)
)

// stateSources are the languages whose code is read for the states: a page has the types of its inputs instead.
var stateSources = []string{".js", ".ts", ".php", ".py", ".rb", ".java", ".go"}

// statesOf returns the words that the code at dir uses for the states of its records, the most used first. A database
// that keeps a state as a text accepts any, but the pages only show the records in one that they know.
func statesOf(dir string) []synth.State {
	times := map[synth.State]int{}
	declared := newEnums()
	eachSource(dir, func(ext string, read func() []byte) {
		if !slices.Contains(stateSources, ext) {
			return
		}
		src := string(read())
		for _, m := range ownedState.FindAllStringSubmatch(src, -1) {
			times[synth.State{Of: m[1], Column: m[2], Value: m[3]}]++
		}
		for _, m := range looseState.FindAllStringSubmatch(src, -1) {
			times[synth.State{Column: m[1], Value: m[2]}]++
		}
		if ext == ".py" {
			choices(src, times)
		}
		declared.read(ext, src)
	})
	for _, s := range slices.Concat(declared.states(), fileNames(dir)) {
		times[s]++
	}
	return slices.SortedFunc(maps.Keys(times), func(a, b synth.State) int {
		return cmp.Or(times[b]-times[a], strings.Compare(a.Of+"."+a.Column+a.Value, b.Of+"."+b.Column+b.Value))
	})
}

// choices adds the values of the lists of choices, which are of the class where they are written.
func choices(src string, times map[synth.State]int) {
	classes := pythonClass.FindAllStringSubmatchIndex(src, -1)
	for _, m := range stateChoices.FindAllStringSubmatchIndex(src, -1) {
		of := ""
		for _, c := range classes {
			if c[0] < m[0] {
				of = src[c[2]:c[3]]
			}
		}
		for _, v := range choiceValue.FindAllStringSubmatch(src[m[4]:m[5]], -1) {
			times[synth.State{Of: of, Column: strings.ToLower(src[m[2]:m[3]]), Value: v[1]}]++
		}
	}
}
