package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CA-DAT-01.2: a Laravel application that stops at the start because of a migration starts once without them, so that
// the data stage names the broken one; any other failure is not touched.
func TestDAT01_2_StartsWithoutABrokenMigration(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Framework: "laravel"}}}
	const done = "app-1  |   0001_01_01_000000_create_users_table .......... 45.10ms DONE\n"
	const fail = "app-1  |   2099_01_01_000000_broken_on_purpose ............ 1.2ms FAIL\n"
	c, ctx := Cascade{}, context.Background()

	assert.False(t, c.leaveMigrations(ctx, &rc, done+"Connection refused"))
	assert.True(t, c.leaveMigrations(ctx, &rc, done+fail))
	assert.Equal(t, map[string]string{"RAILPACK_SKIP_MIGRATIONS": "true", "CACHE_STORE": "file",
		"CACHE_DRIVER": "file"}, rc.Components[0].Env)
	assert.False(t, c.leaveMigrations(ctx, &rc, fail), "only once")

	other := recipe.Recipe{Components: []recipe.Component{{Name: "app", Framework: "django"}}}
	assert.False(t, c.leaveMigrations(ctx, &other, fail))
}
