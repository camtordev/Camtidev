package stack

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"

	"go.yaml.in/yaml/v3"
)

// rulesDir is the folder of the stack rules inside the rules file system.
const rulesDir = "stack"

// Rule recognizes a component from its manifest.
type Rule struct {
	ID        string `yaml:"id"`
	Language  string `yaml:"language"`
	Framework string `yaml:"framework"`
	Kind      string `yaml:"kind"`
	Priority  int    `yaml:"priority"`
	// Manifest is the base name (a glob) of the file that declares the component.
	Manifest string `yaml:"manifest"`
	// Contains is a text the manifest must mention; ContainsRegex is the same with a regular expression.
	Contains      string `yaml:"contains"`
	ContainsRegex string `yaml:"contains_regex"`
	// OnlyIn limits the folders where the manifest counts (relative to the project; "public" counts as ".").
	OnlyIn         []string  `yaml:"only_in"`
	PackageManager string    `yaml:"package_manager"`
	Version        *Source   `yaml:"version"`
	Variants       []Variant `yaml:"variants"`
	Port           int       `yaml:"port"`
	PortFrom       *Source   `yaml:"port_from"`
}

// Source says where to read a value: a JSON path or regular expressions with one capture group, in a file
// relative to the component folder.
type Source struct {
	File  string     `yaml:"file"`
	JSON  []string   `yaml:"json"`
	Regex stringList `yaml:"regex"`
}

// Variant names the build tool of a frontend when the manifest mentions it.
type Variant struct {
	Contains string `yaml:"contains"`
	Name     string `yaml:"name"`
}

type languageIf struct {
	File     string `yaml:"file"`
	Language string `yaml:"language"`
}

type lockfile struct {
	Lockfile string `yaml:"lockfile"`
	Name     string `yaml:"name"`
}

// Signal is evidence of a database engine: a file and a text or regular expression in it.
type Signal struct {
	File     stringList `yaml:"file"`
	Contains []string   `yaml:"contains"`
	Regex    string     `yaml:"regex"`
	// Config says that the file chooses the database, as an address does; a driver only allows it.
	Config bool `yaml:"config"`
	// Code says that the signal is in the Python code of the project (see pythonDatabases); it has no file.
	Code bool `yaml:"code"`
	// PHP says that the signal is in the PHP pages of a project without framework (see phpDatabases); it has no file.
	PHP bool `yaml:"php"`
}

type databaseRule struct {
	Engine  string   `yaml:"engine"`
	Signals []Signal `yaml:"signals"`
}

type ruleFile struct {
	Rules                 []Rule         `yaml:"rules"`
	Databases             []databaseRule `yaml:"databases"`
	LanguageIf            []languageIf   `yaml:"language_if"`
	PackageManagers       []lockfile     `yaml:"package_managers"`
	DefaultPackageManager string         `yaml:"default_package_manager"`
}

// stringList accepts a string or a list of strings in YAML.
type stringList []string

// UnmarshalYAML reads a scalar as a list of one.
func (s *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*s = stringList{n.Value}
		return nil
	}
	var list []string
	if err := n.Decode(&list); err != nil {
		return fmt.Errorf("expected a string or a list of strings: %w", err)
	}
	*s = list
	return nil
}

// compiled is a rule with its regular expressions and the settings of its file.
type compiled struct {
	Rule
	containsRe *regexp.Regexp
	versionRe  []*regexp.Regexp
	portRe     *regexp.Regexp
	langIf     []languageIf
	lockfiles  []lockfile
	defaultPM  string
}

type dbSignal struct {
	Signal
	re *regexp.Regexp
}

type dbEngine struct {
	engine  string
	signals []dbSignal
}

// Rules is the loaded set of stack rules.
type Rules struct {
	components []compiled
	databases  []dbEngine
}

// LoadRules reads every YAML file of the stack folder of files. A rule file with unknown fields, a missing
// field or a malformed regular expression is an error that names the file.
func LoadRules(files fs.FS) (Rules, error) {
	entries, err := fs.ReadDir(files, rulesDir)
	if err != nil {
		return Rules{}, fmt.Errorf("stack: read rules: %w", err)
	}
	var out Rules
	for _, e := range entries {
		if e.IsDir() || path.Ext(e.Name()) != ".yaml" {
			continue
		}
		name := path.Join(rulesDir, e.Name())
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return Rules{}, fmt.Errorf("stack: read %s: %w", name, err)
		}
		var rf ruleFile
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&rf); err != nil {
			return Rules{}, fmt.Errorf("stack: %s: %w", name, err)
		}
		if err := out.add(rf); err != nil {
			return Rules{}, fmt.Errorf("stack: %s: %w", name, err)
		}
	}
	sort.SliceStable(out.components, func(i, j int) bool {
		return out.components[i].Priority > out.components[j].Priority
	})
	return out, nil
}

func (r *Rules) add(rf ruleFile) error {
	for _, rule := range rf.Rules {
		c, err := compile(rule, rf)
		if err != nil {
			return err
		}
		r.components = append(r.components, c)
	}
	for _, d := range rf.Databases {
		engine := dbEngine{engine: d.Engine}
		for _, s := range d.Signals {
			sig := dbSignal{Signal: s}
			if s.Regex != "" {
				re, err := regexp.Compile(s.Regex)
				if err != nil {
					return fmt.Errorf("database %s: regex %q: %w", d.Engine, s.Regex, err)
				}
				sig.re = re
			}
			engine.signals = append(engine.signals, sig)
		}
		r.databases = append(r.databases, engine)
	}
	return nil
}

func compile(rule Rule, rf ruleFile) (compiled, error) {
	if rule.ID == "" || rule.Language == "" || rule.Manifest == "" || rule.Kind == "" {
		return compiled{}, fmt.Errorf("rule %q needs id, language, kind and manifest", rule.ID)
	}
	c := compiled{Rule: rule, langIf: rf.LanguageIf, lockfiles: rf.PackageManagers, defaultPM: rf.DefaultPackageManager}
	var err error
	if rule.ContainsRegex != "" {
		if c.containsRe, err = regexp.Compile(rule.ContainsRegex); err != nil {
			return compiled{}, fmt.Errorf("rule %s: contains_regex: %w", rule.ID, err)
		}
	}
	if rule.Version != nil {
		for _, expr := range rule.Version.Regex {
			re, err := regexp.Compile(expr)
			if err != nil {
				return compiled{}, fmt.Errorf("rule %s: version regex: %w", rule.ID, err)
			}
			c.versionRe = append(c.versionRe, re)
		}
	}
	if rule.PortFrom != nil && len(rule.PortFrom.Regex) > 0 {
		if c.portRe, err = regexp.Compile(rule.PortFrom.Regex[0]); err != nil {
			return compiled{}, fmt.Errorf("rule %s: port regex: %w", rule.ID, err)
		}
	}
	return c, nil
}
