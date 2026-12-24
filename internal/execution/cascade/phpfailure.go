package cascade

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

var (
	// missingExtension matches the extensions that Composer names when it cannot install without them.
	missingExtension = regexp.MustCompile(`--ignore-platform-req=ext-([a-z0-9_]+)|` +
		`requires? ext-([a-z0-9_]+) \S+ -> it is missing`)
	// advisoryBlock is what Composer says when every release that fits has a security notice.
	advisoryBlock = regexp.MustCompile(`not loaded, because they are affected by security advisories`)
)

// noSecurityBlocking lets Composer install releases with security notices: the project asks for them, and here they run
// without Internet.
const noSecurityBlocking = "COMPOSER_NO_SECURITY_BLOCKING"

// completePHP adds to the PHP components what Composer said that is missing, and reports whether it added anything. A
// project without composer.lock says it only then, one package after another: nothing names before the installation
// the extensions of the packages of its packages (urlhub).
func (c Cascade) completePHP(ctx context.Context, rc *recipe.Recipe, component, log string) bool {
	changed := false
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Language != "php" || x.Name != component {
			continue
		}
		have := strings.FieldsFunc(x.BuildEnv[railpackPHPExtensions], func(r rune) bool { return r == ',' || r == ' ' })
		known := len(have)
		for _, m := range missingExtension.FindAllStringSubmatch(log, -1) {
			if ext := m[1] + m[2]; !slices.Contains(have, ext) && !slices.Contains(builtInPHP, ext) {
				have = append(have, ext)
			}
		}
		if len(have) > known {
			slices.Sort(have)
			c.logger().InfoContext(ctx, "extensions that Composer asked for", "component", x.Name, "extensions", have)
			setVar(&x.BuildEnv, railpackPHPExtensions, strings.Join(have, ","))
			changed = true
		}
		if advisoryBlock.MatchString(log) && x.BuildEnv[noSecurityBlocking] == "" {
			setVar(&x.BuildEnv, noSecurityBlocking, "1")
			changed = true
		}
	}
	return changed
}
