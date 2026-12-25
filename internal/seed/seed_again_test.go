package seed_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// unluckySystem fails the first seeds with an error, until none is left.
type unluckySystem struct {
	failures int
	detail   string
	commands []string
}

func (u *unluckySystem) Exec(_ context.Context, _ string, _ map[string]string, cmd ...string) (string, error) {
	line := strings.Join(cmd, " ")
	u.commands = append(u.commands, line)
	if strings.Contains(line, "demo:seed") && u.failures > 0 {
		u.failures--
		return u.detail, errors.New("exit status 1")
	}
	return "", nil
}

func (u *unluckySystem) WebComponent() string { return "app" }
func (u *unluckySystem) WebFramework() string { return "laravel" }

// HU-DAT-02: a seeder with random data that repeats a unique value is tried again on empty tables (ordering); any other
// failure is reported as it is.
func TestDAT02_SeederThatRepeatsAValue(t *testing.T) {
	const taken = "SQLSTATE[23505]: Unique violation: duplicate key value violates unique constraint"
	for name, c := range map[string]struct {
		sys *unluckySystem
		ok  bool
	}{
		"once":    {&unluckySystem{failures: 1, detail: taken}, true},
		"always":  {&unluckySystem{failures: 9, detail: taken}, false},
		"another": {&unluckySystem{failures: 1, detail: "Class not found"}, false},
	} {
		_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: c.sys, SrcDir: t.TempDir(),
			Commands: []string{"php artisan demo:seed"}})
		if c.ok {
			require.NoError(t, err, name)
			assert.Contains(t, strings.Join(c.sys.commands, "\n"), "migrate:fresh --force")
			continue
		}
		require.ErrorIs(t, err, seed.ErrSeedFailed, name)
	}
}
