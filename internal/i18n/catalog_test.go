package i18n_test

import (
	"errors"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/i18n"
)

func baseFS() fstest.MapFS {
	return fstest.MapFS{
		"es.yaml": {Data: []byte("greet: \"Hola, %s\"\nbye: Adiós\n")},
		"en.yaml": {Data: []byte("greet: \"Hello, %s\"\nbye: Bye\n")},
	}
}

func TestLanguages(t *testing.T) {
	t.Run("T-CLI-06.3 a new pt file makes pt available without code changes", func(t *testing.T) {
		fsys := baseFS()
		fsys["pt.yaml"] = &fstest.MapFile{Data: []byte("greet: \"Olá, %s\"\nbye: Tchau\n")}

		catalog, err := i18n.New(fsys)
		require.NoError(t, err)

		assert.Equal(t, []string{"en", "es", "pt"}, catalog.Languages())
		assert.True(t, catalog.Has("pt"))
		assert.Equal(t, "Olá, Ana", catalog.T("pt", "greet", "Ana"))
	})

	t.Run("T-CLI-06.3 files that are not translations are ignored", func(t *testing.T) {
		fsys := baseFS()
		fsys["README.md"] = &fstest.MapFile{Data: []byte("# docs")}
		fsys["i18n.go"] = &fstest.MapFile{Data: []byte("package i18n")}

		catalog, err := i18n.New(fsys)
		require.NoError(t, err)
		assert.Equal(t, []string{"en", "es"}, catalog.Languages())
	})
}

func TestT(t *testing.T) {
	catalog, err := i18n.New(baseFS(), i18n.WithFallback("es"))
	require.NoError(t, err)

	tests := []struct {
		name string
		lang string
		key  string
		args []any
		want string
	}{
		{"T-CLI-06.1 english message", "en", "greet", []any{"Ana"}, "Hello, Ana"},
		{"T-CLI-06.1 spanish message", "es", "bye", nil, "Adiós"},
		{"T-CLI-06.1 unknown language falls back", "fr", "bye", nil, "Adiós"},
		{"T-CLI-06.1 unknown key returns the key", "en", "missing.key", nil, "missing.key"},
		{"T-CLI-06.1 message without verbs ignores args", "en", "bye", []any{"x"}, "Bye"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, catalog.T(tc.lang, tc.key, tc.args...))
		})
	}
}

func TestFallbackLanguageMissingKey(t *testing.T) {
	fsys := fstest.MapFS{
		"es.yaml": {Data: []byte("only.es: solo\n")},
		"en.yaml": {Data: []byte("other: x\n")},
	}
	catalog, err := i18n.New(fsys, i18n.WithFallback("es"))
	require.NoError(t, err)
	assert.Equal(t, "solo", catalog.T("en", "only.es"))
}

func TestKeys(t *testing.T) {
	catalog, err := i18n.New(baseFS())
	require.NoError(t, err)

	assert.Equal(t, []string{"bye", "greet"}, catalog.Keys("en"))
	assert.Nil(t, catalog.Keys("fr"))
}

func TestNewErrors(t *testing.T) {
	tests := []struct {
		name string
		fsys fstest.MapFS
		want error
	}{
		{"no translation files", fstest.MapFS{"x.txt": {Data: []byte("x")}}, i18n.ErrNoLanguages},
		{"nested keys are rejected", fstest.MapFS{"es.yaml": {Data: []byte("a:\n  b: c\n")}}, i18n.ErrInvalidFile},
		{"malformed yaml", fstest.MapFS{"es.yaml": {Data: []byte("a: [\n")}}, i18n.ErrInvalidFile},
		{"invalid language code", fstest.MapFS{"ES_x.yaml": {Data: []byte("a: b\n")}}, i18n.ErrInvalidFile},
		{"duplicate language", fstest.MapFS{
			"es.yaml": {Data: []byte("a: b\n")},
			"es.yml":  {Data: []byte("a: b\n")},
		}, i18n.ErrDuplicateLanguage},
		{"fallback not present", fstest.MapFS{"en.yaml": {Data: []byte("a: b\n")}}, i18n.ErrUnknownLanguage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := i18n.New(tc.fsys, i18n.WithFallback("es"))
			require.Error(t, err)
			assert.True(t, errors.Is(err, tc.want), "got %v", err)
		})
	}
}

func TestEmptyFileIsValid(t *testing.T) {
	catalog, err := i18n.New(fstest.MapFS{"es.yaml": {Data: []byte("")}})
	require.NoError(t, err)
	assert.Equal(t, []string{"es"}, catalog.Languages())
	assert.Empty(t, catalog.Keys("es"))
}

func TestLanguageCodes(t *testing.T) {
	tests := []struct {
		file string
		ok   bool
	}{
		{"pt-br.yaml", true},
		{"fil.yaml", true},
		{"e.yaml", false},
		{"es-.yaml", false},
		{"es-x.yaml", false},
		{"Es.yaml", false},
	}
	for _, tc := range tests {
		t.Run("T-CLI-06.3 "+tc.file, func(t *testing.T) {
			fsys := fstest.MapFS{"es.yaml": {Data: []byte("a: b\n")}, tc.file: {Data: []byte("a: b\n")}}
			_, err := i18n.New(fsys)
			if tc.ok {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, i18n.ErrInvalidFile)
		})
	}
}
