package pack

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// mongoNote warns, in the manifest, about a deployment with sessions whose application uses MongoDB.
const mongoNote = "Warning: sessions do not clone the data of MongoDB. All the links use the MongoDB service of " +
	"the deployment, which starts empty, and an application with the address of MongoDB written in its code cannot " +
	"reach it."

// ImageFile is a file to add to an image: Source on this machine, Path inside the image.
type ImageFile struct {
	Source string
	Path   string
}

// HookImager is a Docker that adds files to an image. A deployment with sessions needs it when the application loads
// the SQL hooks of the sandbox: the Docker guard refuses bind mounts, so the image itself must have them.
type HookImager interface {
	// AddFiles makes an image from the local image ref with the files, and returns its ID (sha256:…).
	AddFiles(ctx context.Context, ref string, files []ImageFile) (string, error)
}

// webService is what a session container takes from the web service of the system.
type webService struct {
	Image       string `yaml:"image"`
	Environment any    `yaml:"environment"`
	Entrypoint  any    `yaml:"entrypoint"`
	Command     any    `yaml:"command"`
	WorkingDir  string `yaml:"working_dir"`
	User        string `yaml:"user"`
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

// addSessionHooks replaces the image of the web service by one that has the SQL hooks its environment loads, taken
// from the copies in the package at out (HU-REP-02). Without sessions, or without hooks, nothing changes.
func addSessionHooks(ctx context.Context, in *RenderInput, out string, d Docker) error {
	if in.Sessions == nil {
		return nil
	}
	web, err := readWebService(in.System, in.Web)
	if err != nil {
		return err
	}
	env := environment(web.Environment)
	in.SharedMongo = usesMongo(env)
	mounts := sandbox.SQLHookVolumes(env)
	if len(mounts) == 0 {
		return nil
	}
	files := make([]ImageFile, 0, len(mounts))
	for _, mount := range mounts {
		src, rest, _ := strings.Cut(mount, ":")
		copied, ok := in.Files[src]
		if !ok {
			return fmt.Errorf("%w: service %s loads %s without mounting it", ErrCompose, in.Web, src)
		}
		files = append(files, ImageFile{Source: filepath.Join(out, filepath.FromSlash(copied)),
			Path: strings.TrimSuffix(rest, ":ro")})
	}
	imager, ok := d.(HookImager)
	if !ok {
		return fmt.Errorf("pack: this Docker cannot add the database hooks to the image of %s", in.Web)
	}
	id, err := imager.AddFiles(ctx, web.Image, files)
	if err != nil {
		return fmt.Errorf("pack: image of the sessions: %w", err)
	}
	in.Images[in.Web], in.HooksInImage = id, true
	return nil
}

// sessionEnvironment is the environment of the session containers, which mount nothing: only the hooks that their
// image has stay. The sessions share MongoDB, so its hook never stays.
func sessionEnvironment(env map[string]string, hooksInImage bool) map[string]string {
	if hooksInImage {
		return sandbox.WithoutMongoHook(env)
	}
	return sandbox.WithoutHooks(env)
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
