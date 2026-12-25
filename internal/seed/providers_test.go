package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// CA-DAT-04.1: the providers of django-allauth get an application, without which the page of the login fails
// (Django-eCommerce-Website); a project without it runs nothing more.
func TestDAT04_1_ProvidersOfAllauth(t *testing.T) {
	for settings, want := range map[string]bool{
		"INSTALLED_APPS = ['allauth.socialaccount.providers.google']\n": true, "INSTALLED_APPS = ['shop']\n": false} {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "settings.py"), []byte(settings), 0o600))
		sys := &fakeSystem{framework: "django"}

		_, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: dir})

		require.NoError(t, err)
		assert.Equal(t, want, slices.ContainsFunc(sys.calls, func(c call) bool {
			return strings.Contains(c.command[len(c.command)-1], "SocialApp.objects.create")
		}), settings)
	}
}
