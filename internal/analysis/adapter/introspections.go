package adapter

import (
	"bytes"
	"io/fs"
	"path"
	"slices"

	"go.yaml.in/yaml/v3"
)

// introspectionDir holds the introspection of the frameworks that have no adapter.
const introspectionDir = "introspection"

// introspectionFile is one file of introspectionDir.
type introspectionFile struct {
	Introspections []struct {
		Frameworks    []string `yaml:"frameworks"`
		Introspection `yaml:",inline"`
	} `yaml:"introspections"`
}

// Introspections reads how the frameworks without an adapter list their routes (HU-ANA-02). Each entry comes as an
// Adapter with only its frameworks and its introspection. They are kept apart from the result of Load on purpose: a
// framework with an adapter counts as covered by static rules, and these are not.
func Introspections(files fs.FS) ([]Adapter, []LoadError) {
	names, err := fs.Glob(files, path.Join(introspectionDir, "*.yaml"))
	if err != nil {
		return nil, []LoadError{{File: introspectionDir, Reason: err.Error()}}
	}
	var out []Adapter
	var problems []LoadError
	for _, name := range names {
		data, err := fs.ReadFile(files, name)
		if err != nil {
			problems = append(problems, LoadError{File: name, Reason: err.Error()})
			continue
		}
		var f introspectionFile
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&f); err != nil {
			problems = append(problems, *yamlProblem(name, err))
			continue
		}
		for _, e := range f.Introspections {
			if len(e.Frameworks) == 0 || len(e.Command) == 0 || e.Parser == "" {
				problems = append(problems, LoadError{File: name,
					Reason: "frameworks, command and parser are required"})
				continue
			}
			spec := e.Introspection
			if spec.CommandFile != "" {
				script, err := fs.ReadFile(files, path.Join(introspectionDir, spec.CommandFile))
				if err != nil {
					problems = append(problems, LoadError{File: name, Reason: err.Error()})
					continue
				}
				spec.Command = append(slices.Clone(spec.Command), string(script))
			}
			out = append(out, Adapter{ID: e.Frameworks[0], Frameworks: e.Frameworks, Introspection: &spec})
		}
	}
	return out, problems
}
