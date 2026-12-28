package cascade

import (
	"bytes"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Candidate is a repair that Bunji prepares from a failure, for the model to choose or for Bunji to try: an identifier,
// the sentence that explains it and its operations, already formed and valid.
type Candidate struct {
	ID         string     `json:"id"`
	Why        string     `json:"why"`
	Operations []RepairOp `json:"operations"`
}

// maxCandidates is how many candidates are offered for one failure.
const maxCandidates = 5

// candidateSource proposes the candidates of one kind for the failure f of the component c, whose files are at dir.
type candidateSource func(rc recipe.Recipe, f *sandbox.Failure, c recipe.Component, dir string) []Candidate

// candidateSources are the kinds of candidates, in the order in which they are offered: the ones that the log names
// with the least doubt first.
var candidateSources = []candidateSource{phpExtensionCandidates, systemPackageCandidates, runtimeCandidates,
	conflictCandidates, databaseCandidates, variableCandidates, codeVariableCandidates, startCandidates}

// candidates returns the candidates for f that change rc and that applyOp and checkRecipe accept, without the ones of
// tried, at most maxCandidates.
func candidates(rc recipe.Recipe, f *sandbox.Failure, src string, tried func(id string) bool) []Candidate {
	c, ok := rc.Component(f.Component)
	if !ok {
		return nil
	}
	dir := ""
	if src != "" {
		dir = filepath.Join(src, filepath.FromSlash(c.Path))
	}
	var out []Candidate
	for _, source := range candidateSources {
		for _, x := range source(rc, f, c, dir) {
			taken := slices.ContainsFunc(out, func(o Candidate) bool { return o.ID == x.ID })
			if taken || tried(x.ID) {
				continue
			}
			if _, err := applyCandidate(rc, x); err == nil {
				out = append(out, x)
			}
		}
	}
	return out[:min(len(out), maxCandidates)]
}

// applyCandidate applies the operations of x to a copy of rc; a candidate that changes nothing is rejected too.
func applyCandidate(rc recipe.Recipe, x Candidate) (recipe.Recipe, error) {
	next := rc
	for _, op := range x.Operations {
		var err error
		if next, err = applyOp(next, op); err != nil {
			return rc, err
		}
	}
	if sameRecipe(rc, next) {
		return rc, reject("candidate %s changes nothing", x.ID)
	}
	return next, nil
}

func sameRecipe(a, b recipe.Recipe) bool {
	x, errA := yaml.Marshal(a)
	y, errB := yaml.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

// phpClasses and phpFunctions name the extension of a class or a function that PHP does not find when it runs.
var (
	phpClasses = map[string]string{"Imagick": "imagick", "Redis": "redis", "ZipArchive": "zip", "SoapClient": "soap",
		"NumberFormatter": "intl", "IntlDateFormatter": "intl", "Collator": "intl", "Normalizer": "intl",
		"Memcached": "memcached", "AMQPConnection": "amqp", "XSLTProcessor": "xsl", "SQLite3": "sqlite3",
		"MongoDB\\Driver\\Manager": "mongodb", "Gmagick": "gmagick"}
	phpFunctionPrefixes = []struct{ prefix, ext string }{{"imagecreate", "gd"}, {"image", "gd"}, {"gd_", "gd"},
		{"mb_", "mbstring"}, {"bcadd", "bcmath"}, {"bcmul", "bcmath"}, {"bcdiv", "bcmath"}, {"bcsub", "bcmath"},
		{"bccomp", "bcmath"}, {"bcscale", "bcmath"}, {"curl_", "curl"}, {"mysqli_", "mysqli"}, {"pg_", "pgsql"},
		{"gmp_", "gmp"}, {"exif_", "exif"}, {"sodium_", "sodium"}, {"ldap_", "ldap"}, {"imap_", "imap"},
		{"zip_", "zip"}, {"grapheme_", "intl"}, {"idn_to_", "intl"}, {"numfmt_", "intl"}}

	phpMissingClass    = regexp.MustCompile(`Class ["']\\?([A-Za-z_\\]+)["'] not found`)
	phpMissingFunction = regexp.MustCompile(`Call to undefined function (?:[\w\\]+\\)?(\w+)\(`)
	phpNamedExtension  = regexp.MustCompile(`(?i)requested PHP extension ([a-z0-9_]+) is missing|` +
		`The "?([a-z0-9_]+)"? (?:PHP )?extension is required|requires the ([a-z0-9_]+) PHP extension|` +
		`\bPHP extension:? ["'\x60]?([a-z0-9_]+)["'\x60]?:? (?:is )?(?:not (?:loaded|installed|enabled)|missing)|` +
		`\bExtension:? ["'\x60]?([a-z0-9_]+)["'\x60]?[ .]+(?:[a-z0-9_]+ )?(?:missing|not (?:loaded|installed))`)
	phpNoDriver = regexp.MustCompile(`could not find driver`)
)

// phpExtensionCandidates proposes the extensions of PHP that the log names, or that a class or a function needs.
func phpExtensionCandidates(rc recipe.Recipe, f *sandbox.Failure, c recipe.Component, _ string) []Candidate {
	if c.Language != "php" {
		return nil
	}
	var wanted []string
	for _, m := range phpMissingClass.FindAllStringSubmatch(f.Log, -1) {
		if ext, ok := phpClasses[m[1]]; ok {
			wanted = append(wanted, ext)
		}
	}
	for _, m := range phpMissingFunction.FindAllStringSubmatch(f.Log, -1) {
		if i := slices.IndexFunc(phpFunctionPrefixes, func(p struct{ prefix, ext string }) bool {
			return strings.HasPrefix(m[1], p.prefix)
		}); i >= 0 {
			wanted = append(wanted, phpFunctionPrefixes[i].ext)
		}
	}
	for _, m := range phpNamedExtension.FindAllStringSubmatch(f.Log, -1) {
		wanted = append(wanted, strings.ToLower(m[1]+m[2]+m[3]+m[4]+m[5]))
	}
	if phpNoDriver.MatchString(f.Log) {
		wanted = append(wanted, databaseDriver(rc), "pdo_mysql", "pdo_pgsql", "pdo_sqlite")
	}
	var out []Candidate
	for _, ext := range wanted {
		if ext != "" && !slices.Contains(builtInPHP, ext) {
			out = append(out, Candidate{ID: "php-extension:" + ext,
				Why:        "PHP lacks the extension " + ext + "; build the image with it",
				Operations: []RepairOp{phpExtensionOp(c, ext)}})
		}
	}
	return out
}

// phpExtensionOp adds ext to the extensions of the build of c.
func phpExtensionOp(c recipe.Component, ext string) RepairOp {
	have := strings.FieldsFunc(c.BuildEnv[railpackPHPExtensions], func(r rune) bool { return r == ',' || r == ' ' })
	if !slices.Contains(have, ext) {
		have = append(have, ext)
	}
	slices.Sort(have)
	return RepairOp{Op: opSetBuildVariable, Component: c.Name, Name: railpackPHPExtensions,
		Value: strings.Join(have, ",")}
}

// missingVariables match the ways in which an application says that a variable it requires has no value.
var missingVariables = []*regexp.Regexp{
	regexp.MustCompile(`KeyError: '([A-Z][A-Z0-9_]+)'`),
	regexp.MustCompile(`(?i)missing (?:required )?(?:environment|env|config(?:uration)?) variables?:? ["'\x60]?` +
		`([A-Z][A-Z0-9_]+)`),
	regexp.MustCompile(`Set the ([A-Z][A-Z0-9_]+) environment variable`),
	regexp.MustCompile(`(?i)environment variable ["'\x60]?([A-Z][A-Z0-9_]+)["'\x60]? (?:is )?` +
		`(?:not set|missing|required|undefined|must be set)`),
	regexp.MustCompile(`(?i:\bset) ["'\x60]?([A-Z][A-Z0-9_]+)["'\x60]? (?i:in (?:your|the) env)`),
	regexp.MustCompile(`\b([A-Z][A-Z0-9_]{2,}) (?:is not set|is not defined|is required|must be set|is missing)`),
	regexp.MustCompile(`UndefinedValueError: ([A-Z][A-Z0-9_]+) not found`),
	regexp.MustCompile(`Environment variable not found: ([A-Z][A-Z0-9_]+)`),
}

// springPlaceholder matches a property of Spring without a value; its variable is the name in capitals (relaxed
// binding).
var springPlaceholder = regexp.MustCompile(`Could not resolve placeholder '([\w.\-]+)'`)

// variableCandidates proposes a fictitious value for every variable without value that the log names, never for a
// database or a port (fictitiousValue). They go together: an application often stops at the first of several.
func variableCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, _ string) []Candidate {
	var names []string
	add := func(name string) {
		_, inEnv := c.Env[name]
		_, inBuild := c.BuildEnv[name]
		if !inEnv && !inBuild && fictitiousValue(name) != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, re := range missingVariables {
		for _, m := range re.FindAllStringSubmatch(f.Log, -1) {
			add(m[1])
		}
	}
	for _, m := range springPlaceholder.FindAllStringSubmatch(f.Log, -1) {
		add(strings.ToUpper(strings.NewReplacer(".", "_", "-", "_").Replace(m[1])))
	}
	if len(names) == 0 {
		return nil
	}
	op := opSetEnv
	if f.Stage != sandbox.StageStart {
		op = opSetBuildVariable
	}
	x := Candidate{ID: "env:" + strings.Join(names, ","),
		Why: "the application requires " + strings.Join(names, ", ") + "; give a fictitious value"}
	for _, name := range names {
		x.Operations = append(x.Operations, RepairOp{Op: op, Component: c.Name, Name: name,
			Value: fictitiousValue(name)})
	}
	return []Candidate{x}
}
