package pack

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/simulators/ca"
)

// MongoNote warns, in the manifest, about a deployment whose sessions share MongoDB.
const MongoNote = "Warning: sessions do not clone the data of MongoDB. All the links use the MongoDB service of " +
	"the deployment, so what a visitor changes there the others see, and an application with the address of MongoDB " +
	"written in its code cannot reach it."

// RedisNote warns about a deployment whose sessions share Redis.
const RedisNote = "Warning: all the links use the Redis service of the deployment. The sessions and the queues of " +
	"each visitor are apart by their own keys, but what the application keeps there for everybody, such as a cache, " +
	"is shared."

// SharesRedis reports whether the sessions of the package share one Redis, as its manifest warns.
func SharesRedis(m manifest.Manifest) bool {
	return noted(m, RedisNote)
}

// dataNote is the note of the data of the package.
func (in RenderInput) dataNote() string {
	var notes []string
	if in.SharedMongo {
		notes = append(notes, MongoNote)
	}
	if in.SharedRedis {
		notes = append(notes, RedisNote)
	}
	return strings.Join(notes, " ")
}

// noted reports whether a component of the manifest has a note.
func noted(m manifest.Manifest, note string) bool {
	return slices.ContainsFunc(m.Components, func(c manifest.Component) bool { return strings.Contains(c.Note, note) })
}

// SharesMongo reports whether the sessions of the package share one MongoDB, as its manifest warns.
func SharesMongo(m manifest.Manifest) bool {
	return noted(m, MongoNote)
}

// ImageFile is a file to add to an image: Source on this machine, Path inside the image. An Archive is a tar whose
// content goes under Path with its owners.
type ImageFile struct {
	Source  string
	Path    string
	Archive bool
}

// HookImager is a Docker that adds files to an image. A deployment with sessions needs it when the application loads
// the SQL hooks of the sandbox: the Docker guard refuses bind mounts, so the image itself must have them.
type HookImager interface {
	// AddFiles makes an image from the local image ref with the files, and returns its ID (sha256:…).
	AddFiles(ctx context.Context, ref string, files []ImageFile) (string, error)
}

// webService is what a session container takes from the web service of the system.
type webService struct {
	Image       string   `yaml:"image"`
	Environment any      `yaml:"environment"`
	Entrypoint  any      `yaml:"entrypoint"`
	Command     any      `yaml:"command"`
	WorkingDir  string   `yaml:"working_dir"`
	User        string   `yaml:"user"`
	Volumes     []any    `yaml:"volumes"`
	DNS         []string `yaml:"dns"`
}

func readWebService(system []byte, name string) (webService, error) {
	var doc struct {
		Services map[string]webService `yaml:"services"`
	}
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return webService{}, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	web, ok := doc.Services[name]
	if !ok {
		return webService{}, fmt.Errorf("%w: web service %s", ErrCompose, name)
	}
	return web, nil
}

// sessionMounts are the files that the image of the web service must have because its session containers mount nothing:
// the hooks of the databases its environment loads and the files with which it trusts the simulators, taken from
// the copies in the package at out (HU-REP-02). There are none without sessions.
func sessionMounts(in *RenderInput, out string) ([]ImageFile, error) {
	if in.Sessions == nil {
		return nil, nil
	}
	web, err := readWebService(in.System, in.Web)
	if err != nil {
		return nil, err
	}
	env := environment(web.Environment)
	in.SharedMongo = !in.clonesMongo() && (in.Mongo != "" || usesMongo(env))
	in.SharedRedis = env["REDIS_URL"] != "" && serviceNamed(in.System, sandbox.RedisService)
	hooks := sandbox.SQLHookVolumes(env)
	if in.clonesMongo() {
		hooks = append(hooks, sandbox.MongoHookVolumes(env)...)
	}
	in.HooksInImage = len(hooks) > 0
	var files []ImageFile
	for _, mount := range slices.Concat(hooks, trustMounts(web.Volumes)) {
		src, rest, _ := strings.Cut(mount, ":")
		copied, ok := in.Files[src]
		if !ok {
			return nil, fmt.Errorf("%w: service %s loads %s without mounting it", ErrCompose, in.Web, src)
		}
		files = append(files, ImageFile{Source: filepath.Join(out, filepath.FromSlash(copied)),
			Path: strings.TrimSuffix(rest, ":ro")})
	}
	return files, nil
}

// serviceNamed reports whether the compose file of the run has a service.
func serviceNamed(system []byte, name string) bool {
	_, err := readWebService(system, name)
	return err == nil
}

// trustMounts are the mounts with which a service trusts the authority of the simulators.
func trustMounts(volumes []any) []string {
	var out []string
	for _, v := range volumes {
		mount := fmt.Sprint(v)
		_, target, _ := strings.Cut(mount, ":")
		switch strings.TrimSuffix(target, ":ro") {
		case ca.ContainerCAPath, ca.PHPIniPath:
			out = append(out, mount)
		}
	}
	return out
}

// sessionEnvironment is the environment of the session containers, which mount nothing: only the hooks that their
// image has stay. The hook of MongoDB stays only when each session has its own.
func sessionEnvironment(env map[string]string, in RenderInput) map[string]string {
	switch {
	case !in.HooksInImage:
		return sandbox.WithoutHooks(env)
	case in.clonesMongo():
		return env
	default:
		return sandbox.WithoutMongoHook(env)
	}
}

// usesMongo reports whether a variable has the address of a MongoDB.
func usesMongo(env map[string]string) bool {
	for _, v := range env {
		if strings.HasPrefix(v, "mongodb://") || strings.HasPrefix(v, "mongodb+srv://") {
			return true
		}
	}
	return false
}
