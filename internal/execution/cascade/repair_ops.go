package cascade

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/workbench"
)

// Operations the repair agent may ask for: a closed set (HU-EJE-03). Nothing outside the recipe can change.
const (
	opSetBuildVariable = "set_build_variable"
	opSetStartCommand  = "set_start_command"
	opAddSystemPackage = "add_system_package"
	opSetRuntime       = "set_runtime_version"
	opSetEnv           = "set_env"
	opAddService       = "add_service"
	opSetDatabaseImage = "set_database_image"
	opWriteRecipeFile  = "write_recipe_file"
)

// MaxRecipeFileBytes is the largest file the agent may write with write_recipe_file.
const MaxRecipeFileBytes = 64 << 10

var (
	errRejected = errors.New("operation rejected")

	varName     = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.\-]*$`)
	versionText = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._\-]*$`)

	// aptVars are the Railpack variables that install system packages in the build and in the image.
	aptVars = []string{"RAILPACK_BUILD_APT_PACKAGES", "RAILPACK_DEPLOY_APT_PACKAGES"}
	// runtimeVars are the Railpack variables that fix the version of a tool.
	runtimeVars = map[string]string{
		"php": railpackPackages, "node": "RAILPACK_NODE_VERSION", "java": "RAILPACK_JDK_VERSION",
		"python": "RAILPACK_PYTHON_VERSION", "ruby": "RAILPACK_RUBY_VERSION",
	}
)

// RepairOp is one operation proposed by the repair agent.
type RepairOp struct {
	Op        string            `json:"op"`
	Component string            `json:"component,omitempty"`
	Name      string            `json:"name,omitempty"`
	Value     string            `json:"value,omitempty"`
	Command   string            `json:"command,omitempty"`
	Tool      string            `json:"tool,omitempty"`
	Version   string            `json:"version,omitempty"`
	Image     string            `json:"image,omitempty"`
	Port      int               `json:"port,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	Path      string            `json:"path,omitempty"`
	Content   string            `json:"content,omitempty"`
}

// reject builds the error of a rejected operation.
func reject(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errRejected, fmt.Sprintf(format, args...))
}

// applyOp applies op to a copy of rc and returns it; the recipe is left as it was when the operation is
// rejected. write_recipe_file is not handled here: it touches the disk (see repairFiles).
func applyOp(rc recipe.Recipe, op RepairOp) (recipe.Recipe, error) {
	if workbench.DisablesChecks(op.Name+"="+op.Value, op.Command, op.Content) {
		return rc, reject("it turns off a check of security")
	}
	next := rc.Clone()
	var err error
	switch op.Op {
	case opSetBuildVariable:
		err = withComponent(&next, op.Component, func(c *recipe.Component) error {
			if !varName.MatchString(op.Name) {
				return reject("%q is not a variable name", op.Name)
			}
			setVar(&c.BuildEnv, op.Name, op.Value)
			return nil
		})
	case opSetStartCommand:
		err = withComponent(&next, op.Component, func(c *recipe.Component) error {
			if strings.TrimSpace(op.Command) == "" {
				return reject("empty start command")
			}
			setVar(&c.BuildEnv, "RAILPACK_START_CMD", op.Command)
			return nil
		})
	case opAddSystemPackage:
		err = withComponent(&next, op.Component, func(c *recipe.Component) error { return addPackage(c, op.Name) })
	case opSetRuntime:
		err = withComponent(&next, op.Component, func(c *recipe.Component) error { return setRuntime(c, op) })
	case opSetEnv:
		err = withComponent(&next, op.Component, func(c *recipe.Component) error {
			if !varName.MatchString(op.Name) {
				return reject("%q is not a variable name", op.Name)
			}
			setVar(&c.Env, op.Name, op.Value)
			return nil
		})
	case opAddService:
		err = addService(&next, op)
	case opSetDatabaseImage:
		err = setDatabaseImage(&next, op)
	default:
		err = reject("unknown operation %q", op.Op)
	}
	if err != nil {
		return rc, err
	}
	if err := checkRecipe(next); err != nil {
		return rc, reject("%s leaves an invalid recipe: %v", op.Op, err)
	}
	return next, nil
}

// databaseImage matches the official images of the databases that the sandbox knows how to start.
var databaseImage = regexp.MustCompile(`^(mysql|postgres|mongo):[\w.-]+$`)

// setDatabaseImage changes the version of a database of the recipe: an old project may use what the one of the
// sandbox no longer has (crud_application).
func setDatabaseImage(rc *recipe.Recipe, op RepairOp) error {
	m := databaseImage.FindStringSubmatch(op.Image)
	if m == nil {
		return reject("%q is not the image of a known database", op.Image)
	}
	engine := map[string]string{"mysql": sandbox.EngineMySQL,
		"postgres": sandbox.EnginePostgres, "mongo": sandbox.EngineMongo}[m[1]]
	for i := range rc.Services {
		s := &rc.Services[i]
		if (op.Name == "" || s.Name == op.Name) && s.Engine == engine {
			s.Image = op.Image
			return nil
		}
	}
	return reject("no %s service called %q", engine, op.Name)
}

func withComponent(rc *recipe.Recipe, name string, fn func(*recipe.Component) error) error {
	i := slices.IndexFunc(rc.Components, func(c recipe.Component) bool { return c.Name == name })
	if i < 0 {
		return reject("unknown component %q", name)
	}
	return fn(&rc.Components[i])
}

func addPackage(c *recipe.Component, name string) error {
	if !packageName.MatchString(name) {
		return reject("%q is not a package name", name)
	}
	for _, v := range aptVars {
		have := strings.Fields(c.BuildEnv[v])
		if !slices.Contains(have, name) {
			have = append(have, name)
		}
		setVar(&c.BuildEnv, v, strings.Join(have, " "))
	}
	return nil
}

func setRuntime(c *recipe.Component, op RepairOp) error {
	name, ok := runtimeVars[op.Tool]
	if !ok {
		return reject("no version variable for tool %q", op.Tool)
	}
	if !versionText.MatchString(op.Version) {
		return reject("%q is not a version", op.Version)
	}
	version := op.Version
	if name == railpackPackages {
		version = op.Tool + "@" + version
	}
	setVar(&c.BuildEnv, name, version)
	return nil
}

func addService(rc *recipe.Recipe, op RepairOp) error {
	if !packageName.MatchString(op.Name) || op.Image == "" {
		return reject("a service needs a name and an image")
	}
	if slices.ContainsFunc(rc.Services, func(s recipe.Service) bool { return s.Name == op.Name }) {
		return reject("service %q already exists", op.Name)
	}
	rc.Services = append(rc.Services, recipe.Service{
		Name: op.Name, Kind: recipe.KindOther, Image: op.Image, Port: op.Port, Env: op.Env,
	})
	return nil
}

// checkRecipe validates rc against the recipe schema.
func checkRecipe(rc recipe.Recipe) error {
	data, err := yaml.Marshal(rc)
	if err != nil {
		return err
	}
	_, err = recipe.Parse(data)
	return err
}

// cleanRecipePath validates the path of write_recipe_file: relative to the work directory, with no way out of it
// and not under the copy of the source.
func cleanRecipePath(p string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(p, `\`, "/"))
	switch {
	case p == "" || path.IsAbs(clean) || clean == "." || clean == ".." || strings.HasPrefix(clean, "../"):
		return "", reject("path %q leaves the work directory", p)
	case clean == "ingest" || strings.HasPrefix(clean, "ingest/") || strings.HasPrefix(clean, ".bunji/"):
		return "", reject("path %q is part of the source", p)
	}
	return clean, nil
}
