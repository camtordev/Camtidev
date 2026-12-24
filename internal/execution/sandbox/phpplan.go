package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// phpPackage in RAILPACK_PACKAGES chooses the version of PHP, that is, its image.
const phpPackage = "php@"

// ComposerUpdate is the build variable, for Bunji and not for Railpack, that resolves the PHP packages again instead of
// installing the locked ones. Railpack has no option for it.
const ComposerUpdate = "BUNJI_COMPOSER_UPDATE"

// composerUpdate resolves the packages again. Composer refuses every release of a framework without support, for its
// security notices; the project already uses them, and here they run without Internet.
const composerUpdate = "env COMPOSER_NO_SECURITY_BLOCKING=1 composer update "

// misePHP matches the line of PHP in the tools that the plan installs, as the text of a JSON string has it.
var misePHP = regexp.MustCompile(`\\n\s*php = \\"[^"\\]*\\"`)

// miseInstall is the order that installs the tools of a plan, as its JSON has it. A project without Node has none left
// once PHP is out, and the plan copies the folders that only an installation makes.
const miseInstall = `"sh -c 'mkdir -p /mise/shims /mise/installs /root/.local/state/mise && mise install'"`

// composerLocal matches what in a composer.json needs files of the project during the installation: patches of its
// packages, and packages that are folders of the project.
var composerLocal = regexp.MustCompile(`"(?:cweagans/composer-patches|symplify/vendor-patches)"|"type"\s*:\s*"path"`)

// composerClassmap reports whether Composer reads files of the project to list their classes, as the seeders of Laravel
// before 8 do: without them the installation stops.
func composerClassmap(manifest []byte) bool {
	type autoload struct {
		Classmap []string `json:"classmap"`
	}
	var doc struct {
		Autoload    autoload `json:"autoload"`
		AutoloadDev autoload `json:"autoload-dev"`
	}
	return json.Unmarshal(manifest, &doc) == nil && len(doc.Autoload.Classmap)+len(doc.AutoloadDev.Classmap) > 0
}

// composerCopy is the order that copies composer.json, the only file of the project that Railpack gives to Composer.
var composerCopy = regexp.MustCompile(`\{\s*(?:"dest"\s*:\s*"composer\.json",\s*"src"\s*:\s*"composer\.json"|` +
	`"src"\s*:\s*"composer\.json",\s*"dest"\s*:\s*"composer\.json")\s*\}`)

// adaptPHP changes in a plan what Railpack has no option for: where PHP comes from, which packages it installs and
// which files of the project at dir Composer sees.
func adaptPHP(plan, dir string, env map[string]string) error {
	fromImage := strings.Contains(env["RAILPACK_PACKAGES"], phpPackage)
	manifest, _ := os.ReadFile(filepath.Join(dir, "composer.json")) // a project of another language has none
	local := composerLocal.Match(manifest) || composerClassmap(manifest)
	if !fromImage && env[PHPApache] == "" && env[ComposerUpdate] == "" && !local {
		return nil
	}
	data, err := os.ReadFile(plan)
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	text := string(data)
	if fromImage {
		text = strings.ReplaceAll(phpFromImage(text), `"mise install"`, miseInstall)
	}
	if local {
		text = composerCopy.ReplaceAllString(text, `{"dest":".","src":"."}`)
	}
	if env[ComposerUpdate] != "" {
		text = strings.ReplaceAll(text, "composer install ", composerUpdate)
	}
	if env[PHPApache] != "" {
		if text, err = phpOnApache(text, env); err != nil {
			return err
		}
	}
	if err := os.WriteFile(plan, []byte(text), 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}

// phpFromImage removes PHP from the tools that a plan installs. The version of PHP can only be chosen as one more
// package, and then Railpack also compiles it, with the image that already has it: the compilation fails and nothing
// would use its result.
func phpFromImage(plan string) string {
	return misePHP.ReplaceAllString(plan, "")
}

// phpProvider returns the options that make Railpack plan a PHP project whose first page is not where it looks for one.
// The configuration is a file of the work directory, never of the project, and an own one of the project wins.
func phpProvider(req BuildRequest) ([]string, error) {
	if req.Env[PHPApache] == "" {
		return nil, nil
	}
	for _, name := range []string{"composer.json", "index.php", "railpack.json"} {
		if _, err := os.Stat(filepath.Join(req.Dir, name)); err == nil {
			return nil, nil
		}
	}
	file := filepath.Join(req.WorkDir, "railpack.json")
	if err := os.WriteFile(file, []byte(`{"provider":"php"}`), 0o600); err != nil {
		return nil, fmt.Errorf("sandbox: write the configuration of Railpack: %w", err)
	}
	from, err := filepath.Abs(req.Dir)
	if err == nil {
		file, err = filepath.Abs(file)
	}
	if err == nil {
		file, err = filepath.Rel(from, file)
	}
	if err != nil {
		return nil, fmt.Errorf("sandbox: configuration of Railpack: %w", err)
	}
	return []string{"--config-file", file}, nil
}
