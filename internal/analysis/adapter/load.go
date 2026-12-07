package adapter

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"sort"

	"go.yaml.in/yaml/v3"
)

// FileName is the name of the file that defines an adapter.
const FileName = "adapter.yaml"

// skipDirs are folders of the rules file system that are not adapters.
var skipDirs = map[string]bool{"stack": true}

// LoadError is an adapter that could not be loaded. The adapter is left out and the others load (CA-ANA-06.2).
type LoadError struct {
	// File is the file with the problem.
	File string
	// Reason says what is wrong.
	Reason string
}

// Error describes the problem.
func (e LoadError) Error() string { return fmt.Sprintf("adapter %s: %s", e.File, e.Reason) }

// Load reads every adapter folder of files. A folder with a broken adapter is reported in the errors and the
// rest still load.
func Load(files fs.FS) ([]Adapter, []LoadError) {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil, []LoadError{{File: ".", Reason: err.Error()}}
	}
	var out []Adapter
	var problems []LoadError
	for _, e := range entries {
		if !e.IsDir() || skipDirs[e.Name()] {
			continue
		}
		a, err := loadOne(files, e.Name())
		if err != nil {
			problems = append(problems, *err)
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, problems
}

func loadOne(files fs.FS, dir string) (Adapter, *LoadError) {
	file := path.Join(dir, FileName)
	data, err := fs.ReadFile(files, file)
	if err != nil {
		return Adapter{}, &LoadError{File: file, Reason: err.Error()}
	}
	var a Adapter
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&a); err != nil {
		return Adapter{}, &LoadError{File: file, Reason: err.Error()}
	}
	if err := validate(a, dir); err != nil {
		return Adapter{}, &LoadError{File: file, Reason: err.Error()}
	}
	for i, q := range a.Queries {
		src, err := fs.ReadFile(files, path.Join(dir, q.File))
		if err != nil {
			return Adapter{}, &LoadError{File: path.Join(dir, q.File), Reason: err.Error()}
		}
		a.Queries[i].Source = string(src)
	}
	return a, nil
}

func validate(a Adapter, dir string) error {
	switch {
	case a.ID == "" || a.Version < 1 || len(a.Frameworks) == 0 || a.Language == "":
		return fmt.Errorf("id, version, frameworks and language are required")
	case a.ID != dir:
		return fmt.Errorf("id %q must be the name of its folder %q", a.ID, dir)
	}
	for _, q := range a.Queries {
		if q.ID == "" || q.File == "" || len(q.AppliesTo) == 0 || len(q.Facts) == 0 {
			return fmt.Errorf("query %q needs id, file, applies_to and facts", q.ID)
		}
		if q.Group != "" && q.Attrs == nil {
			return fmt.Errorf("query %q groups matches but names no attrs", q.ID)
		}
	}
	return nil
}
