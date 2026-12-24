package cascade

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

var (
	// publicVariable matches the variables that a bundler writes in the files of the browser.
	publicVariable = regexp.MustCompile(`^(?:VITE|MIX|REACT_APP|NEXT_PUBLIC|VUE_APP|NUXT_PUBLIC)_\w+$`)
	publicKey      = regexp.MustCompile(`_(?:KEY|ID|TOKEN|DSN)$`)
)

// sampleKey is the key of an external service in the files of the browser. Without any, the library of the service
// stops the whole page (Pusher in the Laravel projects with Echo); with this one, only the service does not answer.
const sampleKey = "bunji-sandbox"

// configurePublicKeys gives the build of the scripts the variables that the example of the project leaves empty, or, in
// a PHP project, any that it has: Railpack does not read that file. An address stays out, since the frontend calls its
// API on its own origin (HU-EJE-08).
func configurePublicKeys(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if !usesNode(*c) || !fileExists(filepath.Join(src, filepath.FromSlash(c.Path), nodeManifest)) {
			continue
		}
		example, err := sandbox.ReadExample(src, c.Path)
		if err != nil {
			continue // the environment of the component reports it
		}
		for _, v := range example {
			_, given := c.BuildEnv[v.Key]
			switch {
			case given || !publicVariable.MatchString(v.Key) || strings.Contains(v.Value, "://"):
			case v.Value == "" && publicKey.MatchString(v.Key):
				setVar(&c.BuildEnv, v.Key, sampleKey)
			case v.Value != "" && c.Language == "php":
				setVar(&c.BuildEnv, v.Key, v.Value)
			}
		}
	}
}
