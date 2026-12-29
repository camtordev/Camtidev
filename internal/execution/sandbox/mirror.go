package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// miseConfig is the asset of a plan with the tools that it installs and the settings of their installer.
const miseConfig = "generated-mise-toml"

const (
	installTools = "mise install"
	// installTwice installs from the places of mirrors and, when one does not have the file, from the usual ones: the
	// variable takes the place of the replacements of the settings. The sums of the files are checked both times.
	installTwice = "sh -c 'mise install || MISE_URL_REPLACEMENTS={} mise install'"
)

// mirrors are the tools whose files the installer takes from an archive that its own publisher asks not to use for the
// current versions, because it is slow and limits who downloads: tool, archive and place of the current versions
// (https://www.apache.org/history/mirror-history.html). Nine projects of Java stopped with that archive out of reach.
var mirrors = []struct{ tool, archive, current string }{
	{"maven", "https://archive.apache.org/dist/", "https://dlcdn.apache.org/"},
}

// adaptDownloads makes a plan try first the current place of the tools of mirrors that it installs.
func adaptDownloads(plan string) error {
	data, err := os.ReadFile(plan)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // the build says it better
	}
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	changed := false
	steps, _ := doc["steps"].([]any)
	for _, s := range steps {
		if step, ok := s.(map[string]any); ok && useMirrors(step) {
			changed = true
		}
	}
	if !changed {
		return nil
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("sandbox: encode the build plan: %w", err)
	}
	if err := os.WriteFile(plan, out, 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}

// useMirrors adds to a step the mirrors of the tools that it installs, and reports whether there was any.
func useMirrors(step map[string]any) bool {
	assets, _ := step["assets"].(map[string]any)
	config, _ := assets[miseConfig].(string)
	var rules strings.Builder
	for _, m := range mirrors {
		if strings.Contains(config, "\n  "+m.tool+" = ") {
			fmt.Fprintf(&rules, "%q = %q\n", m.archive, m.current)
		}
	}
	if rules.Len() == 0 || strings.Contains(config, "url_replacements") {
		return false
	}
	assets[miseConfig] = strings.TrimRight(config, "\n") + "\n\n[settings.url_replacements]\n" + rules.String()
	for _, c := range commandsOf(step) {
		if command, ok := c.(map[string]any); ok && command["cmd"] == installTools {
			command["cmd"] = installTwice
		}
	}
	return true
}
