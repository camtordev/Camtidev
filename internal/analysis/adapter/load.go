package adapter

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// FileName is the name of the file that defines an adapter.
const FileName = "adapter.yaml"

// skipDirs are folders of the rules file system that are not adapters.
var skipDirs = map[string]bool{"stack": true, introspectionDir: true}

// LoadError is an adapter that could not be loaded. The adapter is left out and the others load (CA-ANA-06.2).
type LoadError struct {
	// File is the file with the problem.
	File string
	// Line and Column say where in File, 1-based; zero when the problem has no place.
	Line, Column int
	// Reason says what is wrong.
	Reason string
}

// Error describes the problem with its file and place.
func (e LoadError) Error() string {
	where := e.File
	if e.Line > 0 {
		where = fmt.Sprintf("%s:%d:%d", e.File, e.Line, e.Column)
	}
	return fmt.Sprintf("adapter %s: %s", where, e.Reason)
}

var yamlLine = regexp.MustCompile(`line (\d+)`)

// yamlProblem is a LoadError for a YAML error, with the line the decoder reports.
func yamlProblem(file string, err error) *LoadError {
	p := &LoadError{File: file, Reason: err.Error()}
	if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
		p.Line, _ = strconv.Atoi(m[1])
		p.Column = 1
	}
	return p
}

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
		return Adapter{}, yamlProblem(file, err)
	}
	if err := validate(a, dir); err != nil {
		return Adapter{}, &LoadError{File: file, Reason: err.Error()}
	}
	if in := a.Introspection; in != nil && in.FieldsFile != "" {
		src, err := fs.ReadFile(files, path.Join(dir, in.FieldsFile))
		if err != nil {
			return Adapter{}, &LoadError{File: path.Join(dir, in.FieldsFile), Reason: err.Error()}
		}
		in.FieldsScript = string(src)
	}
	for i, q := range a.Queries {
		src, err := fs.ReadFile(files, path.Join(dir, q.File))
		if err != nil {
			return Adapter{}, &LoadError{File: path.Join(dir, q.File), Reason: err.Error()}
		}
		a.Queries[i].Source = string(src)
		if q.Within == nil {
			continue
		}
		src, err = fs.ReadFile(files, path.Join(dir, q.Within.File))
		if err != nil {
			return Adapter{}, &LoadError{File: path.Join(dir, q.Within.File), Reason: err.Error()}
		}
		q.Within.Source = string(src)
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
		if err := validateContext(q); err != nil {
			return err
		}
	}
	return nil
}

// validateContext checks the parts of a query that look around the match: scope, within and variant.
func validateContext(q Query) error {
	if q.Scope != nil {
		if err := validateScope(q.ID, *q.Scope); err != nil {
			return err
		}
	}
	if w := q.Within; w != nil && (w.File == "" || w.Region == "" || w.Node == "") {
		return fmt.Errorf("query %q: within needs file, region and node", q.ID)
	}
	if v := q.Variant; v != nil && (v.By == "" || v.Of == "" || v.Default == "") {
		return fmt.Errorf("query %q: variant needs by, of and default", q.ID)
	}
	return nil
}

func validateScope(query string, s Scope) error {
	if len(s.Path) > 0 && s.Level != (Level{}) {
		return fmt.Errorf("query %q: scope takes type and field, or path, not both", query)
	}
	for _, l := range s.Levels() {
		if s.From == "" || l.Type == "" || l.Field == "" {
			return fmt.Errorf("query %q: scope needs from, and type and field at every level", query)
		}
	}
	return nil
}
