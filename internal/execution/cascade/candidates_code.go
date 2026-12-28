package cascade

import (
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
	return fictitiousValue(name)
}

// codeVariableCandidates reads, around the lines of the project where a start failed, the variables that the code
// reads and that have no value, and gives them one (E-118): a library refuses a missing key without naming its
// variable ("username is required"), but the trace says where it was called.
func codeVariableCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, dir string) []Candidate {
	if f.Stage != sandbox.StageStart || dir == "" {
		return nil
	}
	var names []string
	for _, at := range projectLines(f.Log) {
		for _, name := range readsAround(dir, at.file, at.line) {
			_, inEnv := c.Env[name]
			if !inEnv && formatValue(name) != "" && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	x := Candidate{ID: "code-env:" + strings.Join(names, ","),
		Why: "the code that failed reads " + strings.Join(names, ", ") + " without a value; give a fictitious one"}
	for _, name := range names {
		x.Operations = append(x.Operations, RepairOp{Op: opSetEnv, Component: c.Name, Name: name,
			Value: formatValue(name)})
	}
	return []Candidate{x}
}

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
