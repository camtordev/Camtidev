package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
)

// laravelCache matches the orders with which a plan keeps the configuration, the events, the routes and the views of
// Laravel already read.
var laravelCache = regexp.MustCompile(`"(php artisan (?:config|event|route|view):cache)"`)

// allowNoCache lets the build go on without the caches of Laravel. They only make it faster, and every order of
// artisan starts the whole application: one that reads its database when it starts, as many do to share its settings
// with all the pages, has none during the build.
func allowNoCache(plan string) error {
	data, err := os.ReadFile(plan)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // the build says it better
	}
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	if !laravelCache.Match(data) {
		return nil
	}
	text := laravelCache.ReplaceAll(data, []byte(`"sh -c '$1 || true'"`))
	if err := os.WriteFile(plan, text, 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}
