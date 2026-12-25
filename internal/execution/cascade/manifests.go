package cascade

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

// manifestNames are the files that say what an application needs and how it starts. None of them holds secrets: a .env
// is never one.
var manifestNames = []string{"requirements.txt", "requirements/common.txt", "requirements/base.txt", "pyproject.toml",
	"Pipfile", "runtime.txt", "package.json", ".nvmrc", "composer.json", "Gemfile", ".ruby-version", "go.mod",
	"pom.xml", "build.gradle", "Procfile"}

// maxManifest and maxManifests bound what the repair agent reads of one file and of all of them.
const (
	maxManifest  = 6000
	maxManifests = 14000
)

// manifests returns the manifests of the components, each between its marks, for the repair agent: the log of a
// failure says what broke, and hardly ever which version the project was written for.
func manifests(src string, rc recipe.Recipe) string {
	if src == "" {
		return ""
	}
	var b strings.Builder
	var seen []string
	for _, c := range rc.Components {
		for _, name := range manifestNames {
			rel := filepath.Join(filepath.FromSlash(c.Path), filepath.FromSlash(name))
			data, err := os.ReadFile(filepath.Join(src, rel))
			if err != nil || slices.Contains(seen, rel) || b.Len() > maxManifests {
				continue
			}
			seen = append(seen, rel)
			data = analysis.DecodeText(data)
			text := strings.ToValidUTF8(string(data[:min(len(data), maxManifest)]), "")
			fmt.Fprintf(&b, "BEGIN MANIFEST %s\n%s\nEND MANIFEST\n", filepath.ToSlash(rel), text)
		}
	}
	return b.String()
}
