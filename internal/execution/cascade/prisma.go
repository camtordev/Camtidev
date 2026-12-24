package cascade

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// railpackBuildCmd replaces the build command that Railpack finds.
const railpackBuildCmd = "RAILPACK_BUILD_CMD"

// generatePrismaClient adds the generation of the Prisma client to the build of the components that use it and do not
// do it themselves. The package generates its client when npm installs it, but Railpack installs the packages before it
// copies the code, so the schema is not there and the application stops at its first import.
func generatePrismaClient(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rc.Components[i].Path), "package.json"))
		if err != nil {
			continue
		}
		var pkg struct {
			Scripts      map[string]string `json:"scripts"`
			Dependencies map[string]string `json:"dependencies"`
		}
		if json.Unmarshal(data, &pkg) != nil || pkg.Dependencies["@prisma/client"] == "" {
			continue
		}
		build := pkg.Scripts["build"]
		if strings.Contains(build+pkg.Scripts["prebuild"], "prisma generate") {
			continue
		}
		command := "npx prisma generate"
		if build != "" {
			command += " && npm run build"
		}
		setVar(&rc.Components[i].BuildEnv, railpackBuildCmd, command)
	}
}
