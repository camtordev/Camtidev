package pack

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/replica"
)

// Files of the package besides those of Render.
const (
	// ReplicaImagesFile holds the image of bunji-replica, which also runs the agent.
	ReplicaImagesFile = "replica.tar"
	// NoDataFile stands for the data template of a system without a database service.
	NoDataFile = "NO-DATABASE.txt"
)

var (
	// ErrExists reports an output folder that already has files; the packager never mixes two packages.
	ErrExists = errors.New("pack: the output folder is not empty")
	// ErrNotRunning reports a run whose system is no longer up, so its data cannot be dumped.
	ErrNotRunning = errors.New("pack: the system of the run is not running")
)

// Database is the database service of the system and its engine (postgres, mysql or mariadb).
type Database struct {
	Service string
	Engine  string
}

// Source is what a package is made of: the artifacts of one run, plus the replica image and its configuration.
type Source struct {
	// ProjectSHA and ToolVersion make the version of the package (CA-EMP-01.2).
	ProjectSHA  string
	ToolVersion string
	// ComposeProject, ComposeFile and ProjectDir are the compose of the run; ProjectDir resolves relative paths.
	ComposeProject string
	ComposeFile    string
	ProjectDir     string
	// Database is nil when the system has no database service.
	Database *Database
	// Mongo is the MongoDB service of the system, beside Database or alone; empty when it has none.
	Mongo string
	// PublishedDir is the model after the review (review/published).
	PublishedDir string
	// RecipeFile is recipe.yml of the run.
	RecipeFile string
	// ReplicaImage is a local image of bunji-replica.
	ReplicaImage string
	// Deploy is the default deploy.yml of the package; bunji deploy copies it once and then keeps the user's.
	Deploy []byte
	// KeyEnv are the variables that may hold the key of the LLM on the server.
	KeyEnv []string
	// Sessions, when set, gives each link of the deployment its own container and database (HU-REP-01).
	Sessions *Sessions
	// Components are the services of the application, whose own files go in their images. Empty leaves the images as
	// they were built.
	Components []string
	// Now stamps the authority of the simulators; nil means the system clock.
	Now func() time.Time
}

// Docker is what the packager needs from Docker.
type Docker interface {
	// ImageID returns the ID (sha256:…) of a local image.
	ImageID(ctx context.Context, ref string) (string, error)
	// Save writes the images to a tar file, as docker save does.
	Save(ctx context.Context, path string, refs []string) error
	// Dump returns the SQL of the database, or the archive of mongodump for MongoDB, of the running system;
	// ErrNotRunning when it is down.
	Dump(ctx context.Context, project, composeFile, projectDir string, db Database) ([]byte, error)
}

// Package writes the package of src to out and returns its sealed manifest (HU-EMP-01).
func Package(ctx context.Context, src Source, out string, d Docker) (manifest.Manifest, error) {
	if err := emptyDir(out); err != nil {
		return manifest.Manifest{}, err
	}
	system, err := os.ReadFile(src.ComposeFile)
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("pack: read compose of the run: %w", err)
	}
	system, closed, err := closeSystem(system, out, src.Now)
	if err != nil {
		return manifest.Manifest{}, err
	}
	if src.Sessions != nil && src.Sessions.Web != "" {
		if system, err = withoutGateway(system); err != nil {
			return manifest.Manifest{}, err
		}
	}
	in, err := renderInput(ctx, src, system, d)
	if err != nil {
		return manifest.Manifest{}, err
	}
	if in.Files, err = copyMounts(system, src.ProjectDir, out, closed); err != nil {
		return manifest.Manifest{}, err
	}
	if err := addToImages(ctx, src, &in, out, d); err != nil {
		return manifest.Manifest{}, err
	}
	if err := writeSystem(in, out); err != nil {
		return manifest.Manifest{}, err
	}
	if err := copyContent(src, out); err != nil {
		return manifest.Manifest{}, err
	}
	if err := writeOAuth(in, out); err != nil {
		return manifest.Manifest{}, err
	}
	if err := writeData(ctx, src, out, d); err != nil {
		return manifest.Manifest{}, err
	}
	if err := saveImages(ctx, in, out, d); err != nil {
		return manifest.Manifest{}, err
	}
	return manifest.Seal(out, packageManifest(src, in, len(in.Files) > 0))
}

// writeSystem writes compose.yml and, in a deployment with sessions, session.json.
func writeSystem(in RenderInput, out string) error {
	composeOut, err := Render(in)
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(out, ComposeFile), composeOut); err != nil {
		return err
	}
	if in.Sessions == nil {
		return nil
	}
	spec, err := SessionSpec(in)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(out, SessionFile), spec)
}

// renderInput pins every image of the run and of the replica by ID and finds where the replica proxies to.
func renderInput(ctx context.Context, src Source, system []byte, d Docker) (RenderInput, error) {
	web, port, err := entry(src, system)
	if err != nil {
		return RenderInput{}, err
	}
	refs, err := serviceImages(system)
	if err != nil {
		return RenderInput{}, err
	}
	in := RenderInput{System: system, Images: map[string]string{}, Web: web, WebPort: port, KeyEnv: src.KeyEnv,
		Sessions: src.Sessions, Mongo: src.Mongo}
	if in.OAuth, err = systemOAuth(system); err != nil {
		return RenderInput{}, err
	}
	if src.Database != nil {
		in.Database = src.Database.Service
		in.DatabaseEngine = "mysql"
		if engineFamily(src.Database.Engine) == "postgres" {
			in.DatabaseEngine = "postgresql"
		}
	}
	if src.Sessions != nil {
		if in.SocketProxyImage, err = d.ImageID(ctx, src.Sessions.SocketProxyImage); err != nil {
			return RenderInput{}, fmt.Errorf("pack: image of %s: %w", SocketProxyService, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		id, err := d.ImageID(ctx, refs[name])
		if err != nil {
			return RenderInput{}, fmt.Errorf("pack: image of %s: %w", name, err)
		}
		in.Images[name] = id
	}
	if in.ReplicaImage, err = d.ImageID(ctx, src.ReplicaImage); err != nil {
		return RenderInput{}, fmt.Errorf("pack: image of %s: %w", ReplicaService, err)
	}
	return in, nil
}

// entry is what the replica talks to: the entry point of the system or, with sessions, their application.
func entry(src Source, system []byte) (string, int, error) {
	if s := src.Sessions; s != nil && s.Web != "" {
		return s.Web, s.WebPort, nil
	}
	return Entry(system)
}

func serviceImages(system []byte) (map[string]string, error) {
	var doc struct {
		Services map[string]struct {
			Image string `yaml:"image"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	out := map[string]string{}
	for name, s := range doc.Services {
		if s.Image == "" {
			return nil, fmt.Errorf("%w: service %s has no image", ErrCompose, name)
		}
		out[name] = s.Image
	}
	return out, nil
}

// copyMounts copies the relative bind-mount sources of the run, such as the Caddyfile of the gateway, to files/, but
// for the ones that are ready in the package.
func copyMounts(system []byte, projectDir, out string, ready map[string]string) (map[string]string, error) {
	var doc struct {
		Services map[string]struct {
			Volumes []any `yaml:"volumes"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCompose, err)
	}
	files := map[string]string{}
	maps.Copy(files, ready)
	for _, svc := range doc.Services {
		for _, v := range svc.Volumes {
			src, _, found := strings.Cut(fmt.Sprint(v), ":")
			if !found || !strings.HasPrefix(src, ".") || files[src] != "" {
				continue
			}
			rel := filepath.Clean(src)
			if rel == "." || strings.HasPrefix(rel, "..") {
				return nil, fmt.Errorf("%w: mount %s is outside the run", ErrCompose, src)
			}
			dst := filepath.ToSlash(filepath.Join(FilesDir, rel))
			if err := copyTree(filepath.Join(projectDir, rel), filepath.Join(out, dst)); err != nil {
				return nil, err
			}
			files[src] = dst
		}
	}
	return files, nil
}

// copyContent copies the published model, the recipe and the default configuration.
func copyContent(src Source, out string) error {
	if err := copyTree(src.PublishedDir, filepath.Join(out, ModelDir)); err != nil {
		return fmt.Errorf("pack: published model: %w", err)
	}
	if err := copyTree(src.RecipeFile, filepath.Join(out, RecipeFile)); err != nil {
		return fmt.Errorf("pack: recipe: %w", err)
	}
	return writeFile(filepath.Join(out, DeployFile), src.Deploy)
}

// writeData writes the data template: the dump of each database, or a note when the system has none.
func writeData(ctx context.Context, src Source, out string, d Docker) error {
	dir := filepath.Join(out, DataDir)
	if src.Mongo != "" {
		if err := writeMongoData(ctx, src, dir, d); err != nil {
			return err
		}
	}
	switch {
	case src.Database == nil && src.Mongo != "":
		return nil
	case src.Database == nil:
		note := "The system has no database service: the replica starts with the data that the images hold.\n"
		return writeFile(filepath.Join(dir, NoDataFile), []byte(note))
	}
	dump, err := d.Dump(ctx, src.ComposeProject, src.ComposeFile, src.ProjectDir, *src.Database)
	if err != nil {
		return err
	}
	return writeShared(dir, DumpFile, dump)
}

// writeShared writes a file that the entrypoint of a database image reads as its own user.
func writeShared(dir, name string, content []byte) error {
	path := filepath.Join(dir, name)
	if err := writeFile(path, content); err != nil {
		return err
	}
	if err := share(dir, sharedDirMode); err != nil {
		return err
	}
	return share(path, sharedFileMode)
}

func saveImages(ctx context.Context, in RenderInput, out string, d Docker) error {
	ids := slices.Compact(slices.Sorted(maps.Values(in.Images)))
	if err := d.Save(ctx, filepath.Join(out, ImagesFile), ids); err != nil {
		return fmt.Errorf("pack: save images of the system: %w", err)
	}
	replicaImages := []string{in.ReplicaImage}
	if in.SocketProxyImage != "" {
		replicaImages = append(replicaImages, in.SocketProxyImage)
	}
	if err := d.Save(ctx, filepath.Join(out, ReplicaImagesFile), replicaImages); err != nil {
		return fmt.Errorf("pack: save image of %s: %w", ReplicaService, err)
	}
	return nil
}

func packageManifest(src Source, in RenderInput, hasFiles bool) manifest.Manifest {
	system := []string{ImagesFile, ComposeFile}
	if hasFiles {
		system = append(system, FilesDir)
	}
	var images []manifest.Image
	for _, name := range slices.Sorted(maps.Keys(in.Images)) {
		images = append(images, manifest.Image{Service: name, Ref: in.Images[name]})
	}
	replica := []manifest.Image{{Service: ReplicaService, Ref: in.ReplicaImage}}
	config := []string{DeployFile, RecipeFile}
	if in.Sessions != nil {
		replica = append(replica, manifest.Image{Service: SocketProxyService, Ref: in.SocketProxyImage})
		config = append(config, SessionFile)
	}
	dataNote := ""
	if in.SharedMongo {
		dataNote = MongoNote
	}
	return manifest.Manifest{
		Version:     manifest.Version(src.ProjectSHA, src.ToolVersion),
		ToolVersion: src.ToolVersion,
		ProjectSHA:  src.ProjectSHA,
		Components: []manifest.Component{
			{Name: manifest.ComponentSystemImages, Paths: system, Images: images},
			{Name: manifest.ComponentReplica, Paths: []string{ReplicaImagesFile}, Images: replica},
			{Name: manifest.ComponentAgent, Paths: []string{ReplicaImagesFile}, Images: replica[:1],
				Note: "The agent runs inside the replica server (" + ReplicaService + ")."},
			{Name: manifest.ComponentModel, Paths: []string{ModelDir}},
			{Name: manifest.ComponentData, Paths: []string{DataDir}, Note: dataNote},
			{Name: manifest.ComponentConfig, Paths: config},
		},
	}
}

func emptyDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return mkdir(dir)
	}
	if err != nil {
		return fmt.Errorf("pack: output folder: %w", err)
	}
	if len(entries) > 0 {
		return fmt.Errorf("%w: %s", ErrExists, dir)
	}
	return nil
}

// systemOAuth is the URL of the login simulator when the system of the run has one.
func systemOAuth(system []byte) (string, error) {
	var doc struct {
		Services map[string]any `yaml:"services"`
	}
	if err := yaml.Unmarshal(system, &doc); err != nil {
		return "", fmt.Errorf("%w: %w", ErrCompose, err)
	}
	return oauthUpstream(doc.Services), nil
}

// writeOAuth writes oauth.json when the replica serves the login simulator (HU-REP-09).
func writeOAuth(in RenderInput, out string) error {
	if in.OAuth == "" {
		return nil
	}
	data, err := OAuthFile()
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(out, replica.OAuthFileName), data)
}
