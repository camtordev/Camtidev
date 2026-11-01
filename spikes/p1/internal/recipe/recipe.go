// Package recipe holds the reproducible description of how a project is built and started.
//
// Throwaway P1 code. The product's recipe is defined by HU-EJE-05 and schemas/recipe.
package recipe

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"go.yaml.in/yaml/v3"
)

// Version of the P1 recipe format.
const Version = 1

// Method is how a component image is obtained.
type Method string

// Build methods, in cascade order.
const (
	MethodCompose  Method = "compose"
	MethodRailpack Method = "railpack"
	MethodImage    Method = "image"
)

// Recipe is the saved result of a successful start.
type Recipe struct {
	Version     int         `yaml:"version"`
	Key         string      `yaml:"key"`
	Method      Method      `yaml:"method"`
	ComposeFile string      `yaml:"composeFile,omitempty"`
	Components  []Component `yaml:"components,omitempty"`
	Services    []Service   `yaml:"services,omitempty"`
	Seed        []Step      `yaml:"seed,omitempty"`
	Health      Health      `yaml:"health"`
	// Answers given by the dev in the assisted flow, by question ID.
	Answers map[string]string `yaml:"answers,omitempty"`
	// LockHash invalidates the recipe when dependency files change (HU-EJE-05).
	LockHash string `yaml:"lockHash"`
}

// Component is a buildable part of the project.
type Component struct {
	Name    string            `yaml:"name"`
	Path    string            `yaml:"path"`
	Method  Method            `yaml:"method"`
	Image   string            `yaml:"image,omitempty"`
	Command string            `yaml:"command,omitempty"`
	Port    int               `yaml:"port"`
	Env     map[string]string `yaml:"env,omitempty"`
	// Railpack options passed to the CLI, e.g. a start command.
	RailpackEnv map[string]string `yaml:"railpackEnv,omitempty"`
}

// Service is a dependency started from an image, such as a database.
type Service struct {
	Name    string            `yaml:"name"`
	Image   string            `yaml:"image"`
	Command []string          `yaml:"command,omitempty"`
	Port    int               `yaml:"port,omitempty"`
	Env     map[string]string `yaml:"env,omitempty"`
	// Ready is an HTTP path that answers once the service accepts work.
	Ready string `yaml:"ready,omitempty"`
}

// Step is a one-off container run after services start, e.g. loading data.
type Step struct {
	Name    string   `yaml:"name"`
	Image   string   `yaml:"image"`
	Command []string `yaml:"command"`
	// MountSource mounts the materialized project read-only at /src.
	MountSource bool `yaml:"mountSource,omitempty"`
}

// Health tells how to decide that the system is up.
type Health struct {
	Component  string `yaml:"component"`
	Path       string `yaml:"path"`
	TimeoutSec int    `yaml:"timeoutSec"`
}

// ErrStale means the dependency files changed since the recipe was saved.
var ErrStale = errors.New("recipe is stale: dependency files changed")

// Load reads a recipe and checks it against the current lock hash.
func Load(path, lockHash string) (Recipe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Recipe{}, fmt.Errorf("read recipe: %w", err)
	}
	var r Recipe
	if err := yaml.Unmarshal(data, &r); err != nil {
		return Recipe{}, fmt.Errorf("parse recipe: %w", err)
	}
	if r.Version != Version {
		return Recipe{}, fmt.Errorf("recipe version %d not supported", r.Version)
	}
	if r.LockHash != lockHash {
		return r, ErrStale
	}
	return r, nil
}

// Save writes the recipe as YAML.
func Save(path string, r Recipe) error {
	r.Version = Version
	data, err := yaml.Marshal(r)
	if err != nil {
		return fmt.Errorf("encode recipe: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create recipe dir: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

var lockFiles = map[string]bool{
	"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true, "composer.lock": true,
	"pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "requirements.txt": true,
	"poetry.lock": true, "go.sum": true, "Gemfile.lock": true,
}

// LockHash hashes every dependency file of the project, skipping vendored directories.
func LockHash(root string) (string, error) {
	var files []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == "vendor" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if !d.IsDir() && lockFiles[d.Name()] {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk project: %w", err)
	}
	sort.Strings(files)
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return "", fmt.Errorf("read %s: %w", f, err)
		}
		rel, _ := filepath.Rel(root, f)
		h.Write([]byte(rel))
		h.Write(data)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
