package sandbox

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	// ListenEnv has the server of a component listen for the other containers too, when it only does for its own: many
	// projects are written to be opened in the machine of their author.
	ListenEnv = "BUNJI_LISTEN_ALL"

	listenNodeName   = "listen-all.cjs"
	listenNodePath   = "/etc/bunji/" + listenNodeName
	listenNodeOption = "--require " + listenNodePath
)

//go:embed listen-all.cjs
var listenNodeHook []byte

// CanListenAll reports whether ListenEnv works with a language.
func CanListenAll(language string) bool {
	return slices.Contains([]string{"python", "javascript", "typescript"}, language)
}

// listenForAll loads the hook of ListenEnv in the components that have it.
func listenForAll(rc recipe.Recipe, workDir string, env map[string]map[string]string) error {
	for _, c := range rc.Components {
		vars := env[c.Name]
		if vars[ListenEnv] == "" {
			continue
		}
		name, hook := listenNodeName, listenNodeHook
		if c.Language == "python" {
			name, hook = sqlPythonName, sqlPythonHook
			if !strings.Contains(vars[pythonPath], sqlPythonDir) {
				vars[pythonPath] = strings.TrimSuffix(sqlPythonDir+":"+vars[pythonPath], ":")
			}
		} else {
			vars[nodeOptions] = strings.TrimSpace(vars[nodeOptions] + " " + listenNodeOption)
		}
		if err := os.WriteFile(filepath.Join(workDir, name), hook, 0o644); err != nil {
			return fmt.Errorf("sandbox: write %s: %w", name, err)
		}
	}
	return nil
}
