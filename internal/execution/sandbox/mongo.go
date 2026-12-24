package sandbox

import (
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	// mongoHookName is the file of the hook, in the work directory, and mongoHookPath where the containers see it.
	mongoHookName = "mongo-redirect.cjs"
	mongoHookPath = "/etc/bunji/" + mongoHookName
	// mongoEnv gives the hook the address of the MongoDB of the sandbox.
	mongoEnv = "BUNJI_MONGO_URI"
	// mongoOption loads the hook.
	mongoOption = "--require " + mongoHookPath
)

// mongoHook sends every MongoDB connection of a Node application to the one of the sandbox. Many projects write the
// address in their code (a config/keys.js with the cluster of the author, or localhost), where no variable reaches it,
// and nothing outside the sandbox answers.
//
//go:embed mongo-redirect.cjs
var mongoHook []byte

// redirectsMongo reports whether the component is a Node application of a recipe with MongoDB.
func redirectsMongo(rc recipe.Recipe, language string) bool {
	return (language == "javascript" || language == "typescript") &&
		slices.ContainsFunc(rc.Services, func(s recipe.Service) bool { return s.Engine == EngineMongo })
}

// redirectMongo loads the hook in the Node components, keeping the options that the project gives to Node.
func redirectMongo(rc recipe.Recipe, workDir string, env map[string]map[string]string) error {
	written := false
	for _, c := range rc.Components {
		if !redirectsMongo(rc, c.Language) {
			continue
		}
		i := slices.IndexFunc(rc.Services, func(s recipe.Service) bool { return s.Engine == EngineMongo })
		vars := env[c.Name]
		vars[mongoEnv] = MongoURI(rc.Services[i].Name)
		option := mongoOption
		if given := vars["NODE_OPTIONS"]; given != "" {
			option = given + " " + option
		}
		vars["NODE_OPTIONS"] = option
		written = true
	}
	if !written {
		return nil
	}
	path := filepath.Join(workDir, mongoHookName)
	// The processes of the containers run as other users.
	if err := os.WriteFile(path, mongoHook, 0o644); err != nil {
		return fmt.Errorf("sandbox: write %s: %w", mongoHookName, err)
	}
	return nil
}

// mongoVolumes mounts the hook in a container whose environment loads it.
func mongoVolumes(env map[string]string) []string {
	if _, ok := env[mongoEnv]; !ok {
		return nil
	}
	return []string{"./" + mongoHookName + ":" + mongoHookPath + ":ro"}
}

// MongoHookVolumes returns the mount of the MongoDB hook that env loads, as SQLHookVolumes does for the SQL ones.
func MongoHookVolumes(env map[string]string) []string {
	return mongoVolumes(env)
}

// WithoutMongoHook returns env without the hook, for a container that does not mount it: Node stops when it cannot find
// a file that NODE_OPTIONS loads.
func WithoutMongoHook(env map[string]string) map[string]string {
	if _, ok := env[mongoEnv]; !ok {
		return env
	}
	out := maps.Clone(env)
	delete(out, mongoEnv)
	out["NODE_OPTIONS"] = strings.TrimSpace(strings.Replace(env["NODE_OPTIONS"], mongoOption, "", 1))
	if out["NODE_OPTIONS"] == "" {
		delete(out, "NODE_OPTIONS")
	}
	return out
}
