package cascade

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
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
		Compose: &recipe.Compose{File: rep.ComposeFile, WebService: web, Port: port, Framework: onlyServer(rep),
			Database: pc.Database()}}
	rc.Normalize()
	return rc, nil
}

// onlyServer returns the framework of the server of a project that has exactly one, or "".
func onlyServer(rep Report) string {
	framework := ""
	for _, c := range rep.Components {
		if isFrontend(c) || c.Language == "static" {
			continue
		}
		if framework != "" {
			return ""
		}
		framework = c.Framework
	}
	return framework
}

// draftRailpack returns the first Railpack recipe of the project: one component per detected part,
// the database and mail services of the sandbox, images by digest.
func draftRailpack(rep Report, project string) (recipe.Recipe, error) {
	if len(rep.Components) == 0 {
		return recipe.Recipe{}, ErrNoComponent
	}
	rc := recipe.Recipe{Method: recipe.MethodRailpack}
	for _, c := range rep.Components {
		name := freeName(componentName(c.Path), rc.Components)
		rc.Components = append(rc.Components, recipe.Component{
			Name: name, Path: c.Path, Language: c.Language, Framework: c.Framework, Port: c.Port,
			Image: fmt.Sprintf("bunji/%s-%s:latest", project, name),
		})
	}
	rc.Services = append(rc.Services, databases(rep.Databases)...)
	for i := range rc.Services {
		if rep.OldMySQL {
			rc.Services[i] = sandbox.WithOldClients(rc.Services[i])
		}
	}
	if rep.Mail {
		rc.Services = append(rc.Services, sandbox.MailCatcher())
	}
	if rep.Login {
		rc.Services = append(rc.Services, sandbox.OIDCSimulator())
	}
	if rep.Storage {
		rc.Services = append(rc.Services, sandbox.S3Storage())
	}
	if rep.Redis {
		rc.Services = append(rc.Services, sandbox.Redis())
	}
	addGateway(&rc, rep)
	rep.Background.apply(&rc)
	rc.Normalize()
	return rc, nil
}

// SameOriginMarker is compiled into a frontend as its API URL and removed from the built files afterwards. An
// empty value does not survive Railpack and BuildKit (the build receives the variable as unset), so the
// browser would call "undefined/api/...".
const SameOriginMarker = "http://bunji-same-origin.invalid"

// apiPrefix is the path prefix the gateway sends to the backend.
const apiPrefix = "/api"

// addGateway adds the gateway when the project has a frontend with an API variable and a backend: the
// frontend is built with the same-origin marker and the gateway sends /api to the backend, so the
// browser needs no CORS (RP-03, HU-EJE-08).
func addGateway(rc *recipe.Recipe, rep Report) {
	front, back := -1, -1
	for i, c := range rep.Components {
		switch {
		case front < 0 && isFrontend(c) && (c.APIVar != "" || c.HardcodedAPI != ""):
			front = i
		case back < 0 && !isFrontend(c) && c.Language != "static":
			back = i
		}
	}
	if front < 0 || back < 0 {
		return
	}
	f, b := rc.Components[front], rc.Components[back]
	if f.BuildEnv == nil && rep.Components[front].APIVar != "" {
		f.BuildEnv = map[string]string{}
	}
	if v := rep.Components[front].APIVar; v != "" {
		f.BuildEnv[v] = SameOriginMarker
		f.StripOrigins = append(f.StripOrigins, SameOriginMarker)
	} else {
		f.StripOrigins = append(f.StripOrigins, rep.Components[front].HardcodedAPI)
	}
	rc.Components[front] = f
	rc.Gateway = &recipe.Gateway{Image: sandbox.GatewayImage, Port: sandbox.GatewayPort, Default: f.Name,
		Routes: []recipe.Route{{Prefix: apiPrefix, Component: b.Name}}}
}

func componentName(path string) string {
	if path == "." || path == "" {
		return "app"
	}
	// The name goes in the tag of an image, which takes few characters: "Lecture25(React)" is not one.
	name := strings.Trim(notInName.ReplaceAllString(strings.ToLower(path), "-"), "-_")
	if name == "" {
		return "app"
	}
	return name
}

// notInName matches what the name of a component cannot have.
var notInName = regexp.MustCompile(`[^a-z0-9_]+`)

// freeName returns name, or name with a number when another component already has it.
func freeName(name string, components []recipe.Component) string {
	free := name
	for n := 2; slices.ContainsFunc(components, func(c recipe.Component) bool { return c.Name == free }); n++ {
		free = fmt.Sprintf("%s-%d", name, n)
	}
	return free
}

// databases returns the database services of the detected engines: the first SQL engine as DBService, and MongoDB
// as DBService too when there is no SQL one, or as MongoName beside it. The engines come sorted by name, so MongoDB
// must never take the place of the SQL database the data stage works on.
func databases(engines []string) []recipe.Service {
	var out []recipe.Service
	mongo := false
	for _, engine := range engines {
		if engine == sandbox.EngineMongo || engine == "mongo" {
			mongo = true
			continue
		}
		if db, ok := sandbox.DatabaseService(engine); ok && len(out) == 0 {
			out = append(out, db)
		}
	}
	if mongo {
		name := sandbox.DBService
		if len(out) > 0 {
			name = sandbox.MongoName
		}
		out = append(out, sandbox.MongoService(name))
	}
	return out
}
