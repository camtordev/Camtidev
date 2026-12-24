package analysis

import (
	"path"
	"slices"
)

// EnvExamples are the names of the files that show the variables of a project without their secrets, the usual one
// first. The ones that start with ".env." reach the copy of the project by name (CA-ING-01.2, D-20).
var EnvExamples = []string{".env.example", ".env.sample", ".env.dist", ".env.template", "env.example", "env.sample",
	"env.dist", "env.template", ".env-example", ".env-sample", ".env_example", ".env_sample", "example.env",
	"sample.env"}

// IsEnvExample reports whether the base name of a file is one of EnvExamples.
func IsEnvExample(file string) bool { return slices.Contains(EnvExamples, path.Base(file)) }
