package cascade

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/camtordev/camtidev/internal/execution/recipe"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

// ErrNoComponent reports a project where the detection finds nothing to build.
var ErrNoComponent = fmt.Errorf("cascade: no buildable component detected")

// composeRecipe returns the recipe that runs the compose file of the project, with its web service
// and port (CA-EJE-01.2).
func composeRecipe(src string, rep Report) (recipe.Recipe, error) {
	data, err := os.ReadFile(filepath.Join(src, filepath.FromSlash(rep.ComposeFile)))
	if err != nil {
		return recipe.Recipe{}, fmt.Errorf("cascade: read compose: %w", err)
	}
	pc, err := sandbox.ParseProjectCompose(data)
	if err != nil {
		return recipe.Recipe{}, err
	}
	web, port, ok := pc.WebService()
	if !ok {
		return recipe.Recipe{}, fmt.Errorf("cascade: compose file %s publishes no port", rep.ComposeFile)
	}
	rc := recipe.Recipe{Method: recipe.MethodCompose,
		Compose: &recipe.Compose{File: rep.ComposeFile, WebService: web, Port: port}}
	rc.Normalize()
	return rc, nil
}

// draftRailpack returns the first Railpack recipe of the project: one component per detected part,
// the database and mail services of the sandbox, images by digest.
func draftRailpack(rep Report, project string) (recipe.Recipe, error) {
	if len(rep.Components) == 0 {
		return recipe.Recipe{}, ErrNoComponent
	}
	rc := recipe.Recipe{Method: recipe.MethodRailpack}
	for _, c := range rep.Components {
		name := componentName(c.Path)
		rc.Components = append(rc.Components, recipe.Component{
			Name: name, Path: c.Path, Language: c.Language, Framework: c.Framework, Port: c.Port,
			Image: fmt.Sprintf("camtidev/%s-%s:latest", project, name),
		})
	}
	for _, engine := range rep.Databases {
		if db, ok := sandbox.DatabaseService(engine); ok {
			rc.Services = append(rc.Services, db)
			break
		}
	}
	if rep.Mail {
		rc.Services = append(rc.Services, sandbox.MailCatcher())
	}
	rc.Normalize()
	return rc, nil
}

func componentName(path string) string {
	if path == "." || path == "" {
		return "app"
	}
	name := strings.ToLower(strings.NewReplacer("/", "-", ".", "-", " ", "-").Replace(path))
	return strings.Trim(name, "-_")
}
