package cascade

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/camtidev/spikes/p1/internal/assist"
	"github.com/camtordev/camtidev/spikes/p1/internal/detect"
	"github.com/camtordev/camtidev/spikes/p1/internal/recipe"
)

// databaseImages maps detected engines to official images used for sandbox services.
var databaseImages = map[string]recipe.Service{
	"postgresql": {Name: "db", Image: "postgres:17-alpine", Port: 5432,
		Env: map[string]string{"POSTGRES_USER": "sandbox", "POSTGRES_PASSWORD": "sandbox", "POSTGRES_DB": "app"}},
	"pgsql": {Name: "db", Image: "postgres:17-alpine", Port: 5432,
		Env: map[string]string{"POSTGRES_USER": "sandbox", "POSTGRES_PASSWORD": "sandbox", "POSTGRES_DB": "app"}},
	"mysql": {Name: "db", Image: "mysql:8.4", Port: 3306,
		Env: map[string]string{"MYSQL_USER": "sandbox", "MYSQL_PASSWORD": "sandbox", "MYSQL_DATABASE": "app",
			"MYSQL_ROOT_PASSWORD": "sandbox"}},
	"mariadb": {Name: "db", Image: "mariadb:11.4", Port: 3306,
		Env: map[string]string{"MARIADB_USER": "sandbox", "MARIADB_PASSWORD": "sandbox", "MARIADB_DATABASE": "app",
			"MARIADB_ROOT_PASSWORD": "sandbox"}},
}

// serviceAnswer is what the dev provides for a service the detection cannot identify.
type serviceAnswer struct {
	Services []recipe.Service `yaml:"services"`
	Seed     []recipe.Step    `yaml:"seed"`
	// URL replaces the variable's localhost default, e.g. http://fuseki:3030/peliculas/query.
	URL string `yaml:"url"`
}

// draftRailpack builds the first recipe for a project without its own container setup.
func draftRailpack(rep detect.Report, src, key string, ask *assist.Asker) (recipe.Recipe, error) {
	rc := recipe.Recipe{Key: key, Method: recipe.MethodRailpack, Answers: map[string]string{}}
	for _, c := range rep.Components {
		name := componentName(c.Path)
		port := detect.ListenPort(src, c)
		if port == 0 {
			port = defaultPort(c)
		}
		rc.Components = append(rc.Components, recipe.Component{
			Name: name, Path: c.Path, Method: recipe.MethodRailpack, Port: port,
			Image: fmt.Sprintf("camtidev-p1/%s-%s:latest", key, name),
			Env:   map[string]string{"PORT": fmt.Sprint(port)},
		})
	}
	if len(rc.Components) == 0 {
		return rc, fmt.Errorf("no buildable component detected")
	}
	addDatabases(&rc, rep)
	if err := resolveServiceHints(&rc, rep, ask); err != nil {
		return rc, err
	}
	health, err := ask.Ask(assist.Question{ID: "health.path",
		Text:   fmt.Sprintf("¿Qué ruta de %s confirma que el sistema funciona? (por defecto /)", rc.Components[0].Name),
		Reason: "la ruta / puede responder 404 aunque falte un servicio, lo que daría un falso positivo"})
	if err != nil {
		return rc, err
	}
	rc.Answers["health.path"] = health
	if health == "" || health == "-" {
		health = "/"
	}
	rc.Health = recipe.Health{Component: rc.Components[0].Name, Path: health, TimeoutSec: 120}
	return rc, nil
}

func addDatabases(rc *recipe.Recipe, rep detect.Report) {
	seen := map[string]bool{}
	for _, db := range rep.Databases {
		svc, ok := databaseImages[db.Value]
		if !ok || seen[svc.Name] {
			continue
		}
		seen[svc.Name] = true
		rc.Services = append(rc.Services, svc)
	}
}

// resolveServiceHints asks once per variable whose default points to a local service.
func resolveServiceHints(rc *recipe.Recipe, rep detect.Report, ask *assist.Asker) error {
	byVar := map[string]detect.ServiceHint{}
	for _, h := range rep.ServiceHints {
		byVar[h.Variable] = h
	}
	vars := make([]string, 0, len(byVar))
	for v := range byVar {
		vars = append(vars, v)
	}
	sort.Strings(vars)
	for _, v := range vars {
		h := byVar[v]
		id := "service." + v
		text := fmt.Sprintf("La variable %s apunta por defecto a %s (archivo %s). ¿Qué servicio es? "+
			"Responde con YAML (services, seed, url) o con 'none'.", v, h.Default, h.File)
		answer, err := ask.Ask(assist.Question{ID: id, Text: text,
			Reason: "ninguna dependencia ni archivo de contenedores declara ese servicio"})
		if err != nil {
			return err
		}
		rc.Answers[id] = answer
		if strings.TrimSpace(answer) == "none" {
			continue
		}
		var sa serviceAnswer
		if err := yaml.Unmarshal([]byte(answer), &sa); err != nil {
			return fmt.Errorf("answer %s is not valid YAML: %w", id, err)
		}
		rc.Services = append(rc.Services, sa.Services...)
		rc.Seed = append(rc.Seed, sa.Seed...)
		for i := range rc.Components {
			if sa.URL != "" {
				rc.Components[i].Env[v] = sa.URL
			}
		}
	}
	return nil
}

func componentName(path string) string {
	if path == "." || path == "" {
		return "app"
	}
	return strings.ReplaceAll(filepath.ToSlash(path), "/", "-")
}

func defaultPort(c detect.Component) int {
	if c.DefaultPort != 0 {
		return c.DefaultPort
	}
	if c.Language == "php" {
		return 8080
	}
	return 3000
}
