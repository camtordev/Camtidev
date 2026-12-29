package cascade

import (
	"cmp"
	"crypto/rand"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// codeLines is how far around the line of a trace the variables are read.
const codeLines = 3

var (
	// projectFrame matches a line of a trace in the code of the project, as the container has it in /app: Node,
	// Python, Ruby and PHP. The libraries are not the project.
	projectFrame = []*regexp.Regexp{
		regexp.MustCompile(`\(?/app/([^\s():]+):(\d+):\d+\)?`),
		regexp.MustCompile(`File "/app/([^"]+)", line (\d+)`),
		regexp.MustCompile(`/app/([^\s:]+\.rb):(\d+):in`),
		regexp.MustCompile(`/app/(\S+\.php)(?: on line |:|\()(\d+)`),
	}
	libraryPath = regexp.MustCompile(`(?:^|/)(?:node_modules|vendor|\.venv|venv|site-packages|gems)/`)
	// envRead matches a read of a variable of the environment in the usual languages.
	envRead = regexp.MustCompile(`process\.env\.([A-Z][A-Z0-9_]+)|process\.env\[['"]([A-Z][A-Z0-9_]+)['"]\]|` +
		`os\.environ(?:\.get\(|\[)\s*['"]([A-Z][A-Z0-9_]+)|getenv\(\s*['"]([A-Z][A-Z0-9_]+)|` +
		`ENV(?:\.fetch\(|\[)\s*['"]([A-Z][A-Z0-9_]+)|\benv\(\s*['"]([A-Z][A-Z0-9_]+)`)
)

// knownFormats are the shapes that some libraries check in a key before they use it: a value without its shape is
// refused as if it were missing. None of them is of a real account.
var knownFormats = []struct {
	name  *regexp.Regexp
	value string
}{
	{regexp.MustCompile(`^TWILIO_(?:ACCOUNT_)?SID$`), "AC" + strings.Repeat("0", 32)},
	{regexp.MustCompile(`^TWILIO_(?:API_KEY|API_SID)$`), "SK" + strings.Repeat("0", 32)},
	{regexp.MustCompile(`^TWILIO_\w*(?:TOKEN|SECRET)$`), strings.Repeat("0", 32)},
	{regexp.MustCompile(`^STRIPE_\w*(?:SECRET|PRIVATE)\w*$`), "sk_test_" + strings.Repeat("0", 24)},
	{regexp.MustCompile(`^STRIPE_\w*PUBLI\w*$`), "pk_test_" + strings.Repeat("0", 24)},
	{regexp.MustCompile(`^STRIPE_\w*WEBHOOK\w*$`), "whsec_" + strings.Repeat("0", 32)},
	{regexp.MustCompile(`^SENDGRID_\w*KEY$`), "SG." + strings.Repeat("0", 22) + "." + strings.Repeat("0", 43)},
	{regexp.MustCompile(`^OPENAI_\w*KEY$`), "sk-" + strings.Repeat("0", 48)},
}

// formatValue returns the value of a variable: the shape that its library checks, or the fictitious one.
func formatValue(name string) string {
	for _, f := range knownFormats {
		if f.name.MatchString(name) {
			return f.value
		}
	}
	if urlVar.MatchString(name) && ownName.MatchString(name) {
		// Its own address changes with each start. Most applications take it from the request when they have none, and
		// a wrong one closes their login ("Invalid origin"): only one that asks for it gets a value.
		return ""
	}
	return fictitiousValue(name)
}

// codeVariableCandidates gives a value to the variables that the code reads and that have none (E-118). A library
// refuses a missing key without naming its variable ("username is required"), so they are read in the lines of the
// trace and, in JavaScript, in the whole project: an application stops at the first one, and the next are only seen
// minutes later, one start for each (Gamezone needs those of Twilio, of Razorpay and the address of its database).
func codeVariableCandidates(rc recipe.Recipe, f *sandbox.Failure, c recipe.Component, dir string) []Candidate {
	if f.Stage != sandbox.StageStart || dir == "" {
		return nil
	}
	var names []string
	for _, at := range projectLines(f.Log) {
		names = append(names, readsAround(dir, at.file, at.line)...)
	}
	var some []string
	if c.Language == "javascript" || c.Language == "typescript" {
		var plain []string
		plain, some = plainReads(dir)
		names = append(names, plain...)
	}
	var out []Candidate
	for _, group := range [][]string{names, slices.Concat(names, some)} {
		x, ok := valuesFor(rc, c, group)
		if ok && !slices.ContainsFunc(out, func(o Candidate) bool { return o.ID == x.ID }) {
			out = append(out, x)
		}
	}
	return out
}

// valuesFor returns the candidate that gives a value to the variables of names that have none, and whether there is
// any.
func valuesFor(rc recipe.Recipe, c recipe.Component, names []string) (Candidate, bool) {
	names = slices.Clone(names)
	slices.Sort(names)
	names = slices.DeleteFunc(slices.Compact(names), func(name string) bool { _, has := c.Env[name]; return has })
	values := storeValues(rc, c, names)
	x := Candidate{}
	var given []string
	for _, name := range names {
		if value := cmp.Or(values[name], formatValue(name)); value != "" {
			given = append(given, name)
			x.Operations = append(x.Operations, RepairOp{Op: opSetEnv, Component: c.Name, Name: name, Value: value})
		}
	}
	if len(given) == 0 {
		return x, false
	}
	x.ID = "code-env:" + strings.Join(given, ",")
	x.Why = "the code reads " + strings.Join(given, ", ") + " without a value; give one to all of them"
	return x, true
}

// storeValues returns the values of the variables with the address of a store of the sandbox: never an invented one.
func storeValues(rc recipe.Recipe, c recipe.Component, names []string) map[string]string {
	var stores []sandbox.Var
	for _, name := range names {
		if databaseVar.MatchString(name) {
			stores = append(stores, sandbox.Var{Key: name})
		}
	}
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: stores, Language: c.Language, Recipe: rc, Port: c.Port},
		rand.Reader)
	if err != nil {
		return nil
	}
	values := map[string]string{}
	for _, v := range stores {
		values[v.Key] = env.Vars[v.Key]
	}
	return values
}

var (
	scriptRead = regexp.MustCompile(`process\.env\.([A-Z][A-Z0-9_]+)`)
	// guardedRead matches a read of a variable that the code can do without: it has a default, or it is asked for.
	guardedRead = regexp.MustCompile(`(?:\bif\s*\(|!|&&|\|\||\?\?|\?)[^;,{]*process\.env\.([A-Z][A-Z0-9_]+)|` +
		`process\.env\.([A-Z][A-Z0-9_]+)\s*\)*\s*(?:\|\||\?\?|&&|\?|[!=]=|=[^=>])`)
	scriptFile = regexp.MustCompile(`\.(?:[cm]?js|ts)$`)
)

// plainReads returns the variables that the scripts of the server at dir read in every place without a default and
// without asking whether they are there, and the ones that they read so in some place only.
func plainReads(dir string) (always, some []string) {
	plain, guarded := map[string]bool{}, map[string]bool{}
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil
		case d.IsDir() && p != dir && (strings.HasPrefix(d.Name(), ".") || notServer.MatchString(d.Name())):
			return filepath.SkipDir
		case d.IsDir() || !scriptFile.MatchString(p):
			return nil
		}
		data, _ := os.ReadFile(p)
		readsOf(string(data), plain, guarded)
		return nil
	})
	for _, name := range slices.Sorted(maps.Keys(plain)) {
		switch {
		case !guarded[name]:
			always = append(always, name)
		case plain[name]:
			some = append(some, name)
		}
	}
	return always, some
}

// readsOf adds to plain the variables that a script reads, true for the ones that some line reads without a guard, and
// to guarded the ones that a line guards.
func readsOf(script string, plain, guarded map[string]bool) {
	for line := range strings.Lines(script) {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		asked := map[string]bool{}
		for _, m := range guardedRead.FindAllStringSubmatch(line, -1) {
			asked[m[1]+m[2]] = true
		}
		maps.Copy(guarded, asked)
		for _, m := range scriptRead.FindAllStringSubmatch(line, -1) {
			plain[m[1]] = plain[m[1]] || !asked[m[1]]
		}
	}
}

// notServer matches the folders whose scripts do not run in the server of the application.
var notServer = regexp.MustCompile(`^(?:node_modules|public|static|dist|build|assets|tests?|__tests__|spec|e2e|` +
	`scripts|coverage|vendor)$`)

type codeLine struct {
	file string
	line int
}

// projectLines returns the first two places of the project that a trace names, the nearest to the failure first.
func projectLines(log string) []codeLine {
	var out []codeLine
	for _, line := range strings.Split(log, "\n") {
		for _, re := range projectFrame {
			m := re.FindStringSubmatch(line)
			if m == nil || libraryPath.MatchString(m[1]) || strings.Contains(m[1], "..") {
				continue
			}
			n, err := strconv.Atoi(m[2])
			at := codeLine{filepath.FromSlash(m[1]), n}
			if err == nil && !slices.Contains(out, at) {
				out = append(out, at)
			}
			break
		}
		if len(out) == 2 {
			break
		}
	}
	return out
}

// readsAround returns the variables that the file reads near a line.
func readsAround(dir, file string, line int) []string {
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return nil
	}
	lines := strings.Split(string(data), "\n")
	from, to := max(line-1-codeLines, 0), min(line+codeLines, len(lines))
	if from >= to {
		return nil
	}
	var out []string
	for _, m := range envRead.FindAllStringSubmatch(strings.Join(lines[from:to], "\n"), -1) {
		out = append(out, strings.Join(m[1:], ""))
	}
	return out
}
