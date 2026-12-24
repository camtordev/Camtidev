package analysis

import (
	"path"
	"regexp"
	"slices"
)

// EnvExamples are the names of the files that show the variables of a project without their secrets, the usual one
// first. The ones that start with ".env." reach the copy of the project by name (CA-ING-01.2, D-20).
var EnvExamples = []string{".env.example", ".env.sample", ".env.dist", ".env.template", "env.example", "env.sample",
	"env.dist", "env.template", ".env-example", ".env-sample", ".env_example", ".env_sample", "example.env",
	"sample.env"}

// otherExample matches the names of the same files that authors invent, such as ENV_FORMAT.json. None starts with
// ".env.": those are only the ones of the list.
var otherExample = regexp.MustCompile(
	`(?i)^env(?:ironment)?[-_.]?(?:example|sample|dist|template|format)(?:\.(?:json|txt|env))?$`)

// IsEnvExample reports whether the base name of a file is one of EnvExamples or a name like them.
func IsEnvExample(file string) bool {
	name := path.Base(file)
	return slices.Contains(EnvExamples, name) || otherExample.MatchString(name)
}

// EnvExample returns which of the files of a folder shows the variables of its project, or "".
func EnvExample(names []string) string {
	for _, known := range EnvExamples {
		if slices.Contains(names, known) {
			return known
		}
	}
	for _, name := range slices.Sorted(slices.Values(names)) {
		if otherExample.MatchString(name) {
			return name
		}
	}
	return ""
}
