package cascade

import (
	"os"
	"path/filepath"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// railpackInstallCmd replaces the command that installs the packages; Railpack then copies the whole project before it.
const railpackInstallCmd = "RAILPACK_INSTALL_CMD"

// venvBin is the folder of the programs of the virtual environment that the installation creates.
const venvBin = "/app/.venv/bin"

// imagePath is the path of the images that Railpack builds.
const imagePath = "/mise/shims:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// requirementsInclude matches a requirements file that includes another one.
var requirementsInclude = regexp.MustCompile(`(?m)^\s*(?:-r|--requirement|-c|--constraint|-e)[ =]\s*\S+`)

// installIncludedRequirements installs with the whole project at hand the requirements.txt that includes other files:
// Railpack copies only that one, and pip stops because it cannot open the others.
func installIncludedRequirements(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "python" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(c.Path), "requirements.txt"))
		if err != nil || !requirementsInclude.Match(data) {
			continue
		}
		setVar(&c.BuildEnv, railpackInstallCmd,
			"python -m venv /app/.venv && "+venvBin+"/pip install -r requirements.txt")
		// Railpack adds the folder to the path only with its own installation, and the start command needs it.
		setVar(&c.Env, "PATH", venvBin+":"+imagePath)
	}
}
