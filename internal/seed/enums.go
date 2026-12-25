package seed

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// The words near a field are a guess of its values; the type that the code declares for it is not. A model that casts
// its status to an enum fails with any other word, so one wrong record breaks every page that lists it
// (inventory-management-system).

// enumSyntax is how a language writes an enum and the fields of a class that have it as their type.
type enumSyntax struct {
	// enum matches the name of an enum and its body, and value each one of its values.
	enum, value *regexp.Regexp
	// use matches a field and the name of its enum. With typeFirst, the name of the enum comes before the one of the
	// field.
	use       *regexp.Regexp
	typeFirst bool
}

var (
	// javaArguments matches the arguments of the constants of a Java enum, which are not values.
	javaArguments = regexp.MustCompile(`\([^()]*\)|"[^"]*"`)
	sourceClass   = regexp.MustCompile(`(?m)^(?:export |default |public |final |abstract |data )*class (\w+)`)
)

func enumSyntaxes() map[string]enumSyntax {
	typescript := enumSyntax{
		enum:  regexp.MustCompile(`\benum\s+(\w+)\s*\{([^}]*)\}`),
		value: regexp.MustCompile(`\w+\s*=\s*['"]([^'"\n]+)['"]`),
		use:   regexp.MustCompile(`(?m)^\s*(?:public |private |readonly )*(\w+)[?!]?\s*:\s*(\w+)\s*(?:[;=]|$)`),
	}
	return map[string]enumSyntax{
		".ts": typescript,
		".php": {
			enum:  regexp.MustCompile(`\benum\s+(\w+)\s*:\s*string\b[^{]*\{([^}]*)`),
			value: regexp.MustCompile(`\bcase\s+\w+\s*=\s*['"]([^'"\n]+)['"]`),
			use:   regexp.MustCompile(`['"](\w+)['"]\s*=>\s*(?:\\?\w+\\)*(\w+)::class`),
		},
		".java": {
			enum:      regexp.MustCompile(`\benum\s+(\w+)[^{]*\{([^;}]*)`),
			value:     regexp.MustCompile(`(?:^|,)\s*([A-Z][A-Z0-9_]*)\b`),
			use:       regexp.MustCompile(`(?m)^\s*(?:private |protected |public )?(\w+)\s+(\w+)\s*[;=]`),
			typeFirst: true,
		},
		".py": {
			enum: regexp.MustCompile(`(?m)^[ \t]*class (\w+)\([^)\n]*\b` +
				`(?:TextChoices|StrEnum|str, ?(?:\w+\.)?Enum)\):` +
				`((?:\n[ \t]*(?:\w+ *= *[^\n]*|#[^\n]*|"""[^\n]*))+)`),
			value: regexp.MustCompile(`(?m)^\s*\w+\s*=\s*\(?\s*['"]([^'"\n]+)['"]`),
			use:   regexp.MustCompile(`(?m)^\s*(\w+)\s*=\s*[^\n]*\bchoices\s*=\s*(?:\w+\.)*?(\w+)\.choices\b`),
		},
	}
}

// enums are the ones that a source declares, and the fields that have one as their type.
type enums struct {
	syntax map[string]enumSyntax
	values map[string][]string
	uses   []enumUse
}

type enumUse struct{ of, column, enum string }

func newEnums() *enums { return &enums{syntax: enumSyntaxes(), values: map[string][]string{}} }

// read adds what a file declares.
func (e *enums) read(ext, src string) {
	s, ok := e.syntax[ext]
	if !ok {
		return
	}
	for _, m := range s.enum.FindAllStringSubmatch(src, -1) {
		body := m[2]
		if ext == ".java" {
			body = javaArguments.ReplaceAllString(body, "")
		}
		for _, v := range s.value.FindAllStringSubmatch(body, -1) {
			e.values[m[1]] = append(e.values[m[1]], v[1])
		}
	}
	classes := sourceClass.FindAllStringSubmatchIndex(src, -1)
	for _, m := range s.use.FindAllStringSubmatchIndex(src, -1) {
		of := ""
		for _, c := range classes {
			if c[0] < m[0] {
				of = src[c[2]:c[3]]
			}
		}
		column, enum := src[m[2]:m[3]], src[m[4]:m[5]]
		if s.typeFirst {
			column, enum = enum, column
		}
		if of != "" {
			e.uses = append(e.uses, enumUse{of: of, column: column, enum: enum})
		}
	}
}

// states returns the values of the fields whose type is an enum of the code.
func (e *enums) states() []synth.State {
	var out []synth.State
	for _, u := range e.uses {
		for _, v := range e.values[strings.TrimSpace(u.enum)] {
			out = append(out, synth.State{Of: u.of, Column: u.column, Value: v, Declared: true})
		}
	}
	return out
}
