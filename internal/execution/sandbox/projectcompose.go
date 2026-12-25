package sandbox

import (
	"path"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// databaseImages match the images of the SQL databases by the last part of their name, without its tag.
var databaseImages = map[string]*regexp.Regexp{
	EnginePostgres: regexp.MustCompile(`^(postgres|postgresql|postgis|pgvector|timescaledb)\b`),
	EngineMySQL:    regexp.MustCompile(`^(mysql|mariadb|percona)(-server)?$`),
}

// Database returns the SQL database that the compose file starts, or nil when it has none or more than one: nothing in
// the file says which one has the data of the application.
func (pc ProjectCompose) Database() *recipe.ComposeDatabase {
	var found *recipe.ComposeDatabase
	for service, image := range pc.Images {
		name, _, _ := strings.Cut(path.Base(image), "@")
		name, _, _ = strings.Cut(name, ":")
		for engine, re := range databaseImages {
			if !re.MatchString(name) {
				continue
			}
			if found != nil {
				return nil
			}
			found = &recipe.ComposeDatabase{Service: service, Engine: engine}
		}
	}
	return found
}
