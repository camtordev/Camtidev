package sandbox

import (
	_ "embed"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

const (
	// sqlEnv gives the hooks the address of the SQL database of the sandbox.
	sqlEnv = "BUNJI_SQL_URL"
	// sqlNodeName is the hook of Node in the work directory, sqlNodePath where the containers see it and sqlNodeOption
	// loads it.
	sqlNodeName   = "sql-redirect.cjs"
	sqlNodePath   = "/etc/bunji/" + sqlNodeName
	sqlNodeOption = "--require " + sqlNodePath
	// sqlPythonName is the hook of Python in the work directory. Python loads it in every start, whatever interpreter
	// or virtual environment runs, because it finds it as the module sitecustomize in a folder of PYTHONPATH.
	sqlPythonName = "sql_redirect.py"
	sqlPythonDir  = "/etc/bunji/python"
	sqlPythonPath = sqlPythonDir + "/sitecustomize.py"
)

// Variables with which each language loads its hook.
const (
	nodeOptions = "NODE_OPTIONS"
	pythonPath  = "PYTHONPATH"
)

// sqlNodeHook and sqlPythonHook send every connection of the SQL drivers of a language to the database of the sandbox.
// Many projects write the address in their code (root at localhost), where no variable reaches it.
var (
	//go:embed sql-redirect.cjs
	sqlNodeHook []byte
	//go:embed sql_redirect.py
	sqlPythonHook []byte
)

// sqlURL returns the address of the SQL database of the sandbox, or "" when the recipe has none.
func sqlURL(rc recipe.Recipe) string {
	db, ok := serviceOf(rc, recipe.KindDatabase)
	if !ok || db.Engine != EngineMySQL && db.Engine != EnginePostgres {
		return ""
	}
	return databaseURL(db)
}

// databaseURL returns the address of a SQL database service.
func databaseURL(db recipe.Service) string {
	return db.Engine + "://" + DBUser + ":" + DBPassword + "@" + db.Name + ":" + strconv.Itoa(db.Port) + "/" + DBName
}

// redirectSQL loads the hooks in the components of Python and Node of a recipe with a SQL database (CA-DAT-01.3), and
// keeps what the project gives to those languages.
func redirectSQL(rc recipe.Recipe, workDir string, env map[string]map[string]string) error {
	url := sqlURL(rc)
	if url == "" {
		return nil
	}
	hooks := map[string][]byte{}
	for _, c := range rc.Components {
		vars := env[c.Name]
		switch c.Language {
		case "javascript", "typescript":
			vars[nodeOptions] = strings.TrimSpace(vars[nodeOptions] + " " + sqlNodeOption)
			hooks[sqlNodeName] = sqlNodeHook
		case "python":
			// First, so that Python finds this sitecustomize; the hook runs the one of the project.
			vars[pythonPath] = strings.TrimSuffix(sqlPythonDir+":"+vars[pythonPath], ":")
			hooks[sqlPythonName] = sqlPythonHook
		default:
			continue
		}
		vars[sqlEnv] = url
	}
	for name, hook := range hooks {
		// The processes of the containers run as other users.
		if err := os.WriteFile(filepath.Join(workDir, name), hook, 0o644); err != nil {
			return fmt.Errorf("sandbox: write %s: %w", name, err)
		}
	}
	return nil
}

// sqlVolumes mounts the hooks of SQL and Redis in a container whose environment loads them.
func sqlVolumes(env map[string]string) []string {
	var out []string
	if env[sqlEnv] != "" && strings.Contains(env[nodeOptions], sqlNodeOption) {
		out = append(out, "./"+sqlNodeName+":"+sqlNodePath+":ro")
	}
	if env[redisEnv] != "" && strings.Contains(env[nodeOptions], redisNodeOption) {
		out = append(out, "./"+redisNodeName+":"+redisNodePath+":ro")
	}
	if env[ListenEnv] != "" && strings.Contains(env[nodeOptions], listenNodeOption) {
		out = append(out, "./"+listenNodeName+":"+listenNodePath+":ro")
	}
	if env[sqlEnv]+env[redisEnv]+env[ListenEnv] != "" && strings.Contains(env[pythonPath], sqlPythonDir) {
		out = append(out, "./"+sqlPythonName+":"+sqlPythonPath+":ro")
	}
	if env[EarlyReadsEnv] != "" {
		out = append(out, "./"+earlyReadsName+":"+earlyReadsDir+earlyReadsName+":ro",
			"./"+earlyReadsIni+":"+earlyReadsDir+earlyReadsIni+":ro")
	}
	if env[EnvFileEnv] != "" {
		out = append(out, "./"+envFileName+":"+envFilePath+":ro")
	}
	return out
}

// SQLHookVolumes returns the mounts of the SQL and Redis hooks that env loads, as "./file:/path:ro", for whoever
// needs the files inside an image instead: the session containers of the replica mount nothing.
func SQLHookVolumes(env map[string]string) []string {
	return sqlVolumes(env)
}

// hookVolumes mounts the hooks that the environment of a container loads.
func hookVolumes(env map[string]string) []string {
	return slices.Concat(mongoVolumes(env), sqlVolumes(env))
}

// WithoutHooks returns env without the hooks of the databases, for a container that does not mount them.
func WithoutHooks(env map[string]string) map[string]string {
	env = WithoutMongoHook(env)
	if env[sqlEnv]+env[redisEnv]+env[ListenEnv]+env[EnvFileEnv]+env[EarlyReadsEnv] == "" {
		return env
	}
	out := maps.Clone(env)
	delete(out, ListenEnv)
	delete(out, EnvFileEnv)
	if out[EarlyReadsEnv] != "" {
		delete(out, EarlyReadsEnv)
		delete(out, phpScanDir)
	}
	without(out, nodeOptions, listenNodeOption)
	delete(out, sqlEnv)
	delete(out, redisEnv)
	without(out, nodeOptions, sqlNodeOption)
	without(out, nodeOptions, redisNodeOption)
	without(out, pythonPath, sqlPythonDir)
	return out
}

// without removes text from the variable name, and the variable when nothing else is in it.
func without(env map[string]string, name, text string) {
	value, ok := env[name]
	if !ok {
		return
	}
	if env[name] = strings.Trim(strings.Replace(value, text, "", 1), " :"); env[name] == "" {
		delete(env, name)
	}
}
