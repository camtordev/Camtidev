package workbench

import (
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
)

// envRead matches the ways in which the usual languages read a variable of the environment.
var envRead = regexp.MustCompile(`(?:process\.env\.|import\.meta\.env\.)([A-Z][A-Z0-9_]+)|` +
	`(?:process\.env|os\.environ|ENV|\$_ENV|\$_SERVER)\[\s*['"]([A-Z][A-Z0-9_]+)['"]|` +
	`(?:ENV\.fetch|getenv|environ\.get|\benv|\bconfig|Getenv)\(\s*['"]([A-Z][A-Z0-9_]+)['"]|` +
	`\$\{([A-Z][A-Z0-9_]+)[:}]`)

// maxNames bounds the list of variables.
const maxNames = 80

// EnvNames returns the variables of the environment that the code reads, sorted: without them a model guesses the name
// of the one that is missing.
func (p *Project) EnvNames() []string {
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		return nil
	}
	defer func() { _ = root.Close() }()
	names := map[string]bool{}
	_ = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if slices.Contains(skippedDirs, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		for _, m := range envRead.FindAllStringSubmatch(codeAt(root, name, d), -1) {
			for _, n := range m[1:] {
				names[n] = n != ""
			}
		}
		return nil
	})
	delete(names, "")
	found := slices.Sorted(maps.Keys(names))
	return found[:min(len(found), maxNames)]
}
