package ingest

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Many projects only publish an example of their configuration, and their instructions say to copy it with its real
// name: "application-example.properties" for application.properties, "config.example.php" for config.php. Without that
// step nothing works, and in one that starts all the same every page fails (java-springboot-courier-management-system).

// configName matches the names of the files of configuration that a program reads by itself.
const configName = `(?:application|bootstrap|app|config|configuration|conf|settings|local[_-]?settings|` +
	`settings[_-]?local|database|db|connection|secrets|credentials|parameters|params|constants|keys|local|` +
	`env|wp-config)`

// exampleWord is how the example says that it is one.
const exampleWord = `(?:example|sample|template|dist)`

var exampleConfigs = []*regexp.Regexp{
	// application-example.properties, config.sample.php and example.config.js, also with .txt behind.
	regexp.MustCompile(`(?i)^(` + configName + `)[-._]` + exampleWord + `(\.` + configExt + `)(?:\.txt)?$`),
	regexp.MustCompile(`(?i)^` + exampleWord + `[-._](` + configName + `)(\.` + configExt + `)(?:\.txt)?$`),
	// database.yml.example and settings.py.dist.
	regexp.MustCompile(`(?i)^(` + configName + `)(\.` + configExt + `)[-._]` + exampleWord + `$`),
}

const configExt = `(?:properties|ya?ml|json|php|py|js|cjs|mjs|ts|ini|toml|rb|cfg)`

// notConfigs are the folders whose files are not read by the application.
var notConfigs = []string{"node_modules", "vendor", ".git", ".github", "docs", "doc", "test", "tests", "spec",
	"cypress", "examples", "example", "public", "static", "dist"}

// configOf returns the name of the file that an example is of, or "".
func configOf(name string) string {
	for _, re := range exampleConfigs {
		if m := re.FindStringSubmatch(name); m != nil {
			return m[1] + m[2]
		}
	}
	return ""
}

// completeConfigs writes in the copy at dir, never in the project, each configuration that only has an example, and
// returns their paths. One that is there is never changed.
func completeConfigs(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("ingest: open the copy: %w", err)
	}
	defer func() { _ = root.Close() }()
	var made []string
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && slices.Contains(notConfigs, strings.ToLower(d.Name())) {
				return fs.SkipDir
			}
			return nil
		}
		name := configOf(d.Name())
		if name == "" || !d.Type().IsRegular() {
			return nil
		}
		target := path.Join(path.Dir(p), name)
		if _, err := root.Lstat(target); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		data, err := root.ReadFile(p)
		if err != nil {
			return err
		}
		made = append(made, target)
		return root.WriteFile(target, data, 0o644)
	})
	if err != nil {
		return nil, fmt.Errorf("ingest: complete the configuration: %w", err)
	}
	return made, nil
}
