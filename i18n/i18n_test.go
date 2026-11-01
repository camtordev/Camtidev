package i18n_test

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	i18nfiles "github.com/camtordev/camtidev/i18n"
	"github.com/camtordev/camtidev/internal/i18n"
)

func TestTranslationFiles(t *testing.T) {
	catalog, err := i18n.New(i18nfiles.Files())
	require.NoError(t, err)
	// verbs matches fmt verbs such as %s, %q, %d or %.4f.
	verbs := regexp.MustCompile(`%[-+# 0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)

	t.Run("T-CLI-06.2 es and en have identical key sets", func(t *testing.T) {
		require.Contains(t, catalog.Languages(), "es")
		require.Contains(t, catalog.Languages(), "en")
		assert.Equal(t, catalog.Keys("es"), catalog.Keys("en"))
		assert.NotEmpty(t, catalog.Keys("es"))
	})

	t.Run("T-CLI-06.2 every shipped language has the same keys as es", func(t *testing.T) {
		for _, lang := range catalog.Languages() {
			assert.Equal(t, catalog.Keys("es"), catalog.Keys(lang), "language %s", lang)
		}
	})

	t.Run("T-CLI-06.2 messages keep the same fmt verbs in every language", func(t *testing.T) {
		for _, key := range catalog.Keys("es") {
			want := verbs.FindAllString(catalog.T("es", key), -1)
			for _, lang := range catalog.Languages() {
				assert.Equal(t, want, verbs.FindAllString(catalog.T(lang, key), -1), "%s in %s", key, lang)
			}
		}
	})

	t.Run("T-CLI-06.2 no message is empty", func(t *testing.T) {
		for _, lang := range catalog.Languages() {
			for _, key := range catalog.Keys(lang) {
				assert.NotEmpty(t, catalog.T(lang, key), "%s in %s", key, lang)
			}
		}
	})
}
