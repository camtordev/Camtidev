package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The .env of the developer never comes with the project (CA-ING-01.2), and the ones of GitHub do not bring it either:
// docker compose refuses the whole file when a service names it in env_file, and the images of a project that starts
// well were never built (E-Commerce, Rural-Health-AI). The file is written next to the isolated copy, with the example
// of the project and the variables that its code asks for, and the override of the compose file points to it.

const (
	// EnvFileEnv has a component find an empty .env in its folder. The loaders of most languages stop without the file
	// even when every variable has its value in the environment, which is where the sandbox puts them.
	EnvFileEnv = "BUNJI_ENV_FILE"

	envFileName = "empty.env"
	envFilePath = "/app/.env"
)

// writeEmptyEnvFile writes the file of EnvFileEnv when a component has it.
func writeEmptyEnvFile(workDir string, env map[string]map[string]string) error {
	for _, vars := range env {
		if vars[EnvFileEnv] == "" {
			continue
		}
		text := []byte("# The variables are in the environment.\n")
		if err := os.WriteFile(filepath.Join(workDir, envFileName), text, 0o644); err != nil {
			return fmt.Errorf("sandbox: write %s: %w", envFileName, err)
		}
		return nil
	}
	return nil
}

// envFiles returns the files of an env_file entry: a name, a list of names or a list of {path, required}.
func envFiles(entry any) []string {
	switch v := entry.(type) {
	case string:
		return []string{v}
	case []any:
		var out []string
		for _, e := range v {
			out = append(out, envFiles(e)...)
		}
		return out
	case map[string]any:
		if name, ok := v["path"].(string); ok {
			return []string{name}
		}
	}
	return nil
}

// MissingEnvFiles returns, relative to src and sorted, the env files that the compose file names and that the project
// does not have. One outside src or with a variable in its name is left out.
func (pc ProjectCompose) MissingEnvFiles(src, composeFile string) []string {
	var out []string
	for _, name := range pc.EnvFiles {
		file := path.Join(path.Dir(filepath.ToSlash(composeFile)), filepath.ToSlash(name))
		if strings.Contains(name, "$") || !filepath.IsLocal(filepath.FromSlash(file)) || slices.Contains(out, file) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(src, filepath.FromSlash(file))); errors.Is(err, fs.ErrNotExist) {
			out = append(out, file)
		}
	}
	slices.Sort(out)
	return out
}

// projectEnvDir is the folder of the work directory with the env files that the project lacks.
const projectEnvDir = "project-env"

// envPaths returns where compose finds the env files of each service that lacks some of them: the ones that
// WriteEnvFile wrote in workDir, and the others where they are.
func (pc ProjectCompose) envPaths(src, workDir, composeFile string) (map[string][]string, error) {
	out := map[string][]string{}
	for service, names := range pc.ServiceEnv {
		var paths []string
		found := false
		for _, name := range names {
			file := path.Join(path.Dir(filepath.ToSlash(composeFile)), filepath.ToSlash(name))
			own := filepath.Join(workDir, projectEnvDir, filepath.FromSlash(file))
			switch {
			case strings.Contains(name, "$") || filepath.IsAbs(name):
				paths = append(paths, name)
				continue
			case filepath.IsLocal(filepath.FromSlash(file)) && isFile(own):
				found = true
			default:
				own = filepath.Join(src, filepath.FromSlash(file))
			}
			abs, err := filepath.Abs(own)
			if err != nil {
				return nil, fmt.Errorf("sandbox: env file of %s: %w", service, err)
			}
			paths = append(paths, strings.ReplaceAll(abs, "$", "$$"))
		}
		if found {
			out[service] = paths
		}
	}
	return out, nil
}

// WriteEnvFile writes an env file that the project lacks in the work directory. A value of several lines is left out:
// the format has no way to write it that every reader understands.
func WriteEnvFile(workDir, file string, vars map[string]string) error {
	names := make([]string, 0, len(vars))
	for name, value := range vars {
		if !strings.ContainsAny(value, "\r\n") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	var b strings.Builder
	for _, name := range names {
		fmt.Fprintf(&b, "%s=%s\n", name, dotenvValue(vars[name]))
	}
	target := filepath.Join(workDir, projectEnvDir, filepath.FromSlash(file))
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("sandbox: folder of %s: %w", file, err)
	}
	if err := os.WriteFile(target, []byte(b.String()), 0o600); err != nil {
		return fmt.Errorf("sandbox: write %s: %w", file, err)
	}
	return nil
}

// plainValue matches the values that need no quotes.
var plainValue = regexp.MustCompile(`^[\w./:@%+,=?&-]*$`)

// dotenvValue quotes a value when it has something that a reader would take for a comment, a variable or its end.
func dotenvValue(v string) string {
	if plainValue.MatchString(v) || strings.Contains(v, "'") {
		return v
	}
	return "'" + v + "'"
}
