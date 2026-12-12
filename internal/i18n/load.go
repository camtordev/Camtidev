package i18n

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// loadAll reads every translation file at the root of fsys.
func loadAll(fsys fs.FS) (map[string]map[string]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("i18n: read translations: %w", err)
	}
	messages := make(map[string]map[string]string)
	for _, entry := range entries {
		lang, ok := languageOf(entry)
		if !ok {
			continue
		}
		if !validLangCode(lang) {
			return nil, fmt.Errorf("%w: %q is not a language code", ErrInvalidFile, entry.Name())
		}
		if _, dup := messages[lang]; dup {
			return nil, fmt.Errorf("%w: %q", ErrDuplicateLanguage, lang)
		}
		msgs, err := loadFile(fsys, entry.Name())
		if err != nil {
			return nil, err
		}
		messages[lang] = msgs
	}
	if len(messages) == 0 {
		return nil, ErrNoLanguages
	}
	return messages, nil
}

// languageOf returns the language code of a translation file, or false when entry is not one.
func languageOf(entry fs.DirEntry) (string, bool) {
	if entry.IsDir() {
		return "", false
	}
	ext := path.Ext(entry.Name())
	if ext != ".yaml" && ext != ".yml" {
		return "", false
	}
	return strings.TrimSuffix(entry.Name(), ext), true
}

// loadFile decodes one flat YAML file of string keys and string values.
func loadFile(fsys fs.FS, name string) (map[string]string, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("i18n: read %s: %w", name, err)
	}
	msgs := make(map[string]string)
	if len(bytes.TrimSpace(data)) == 0 {
		return msgs, nil
	}
	if err := yaml.Unmarshal(data, &msgs); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrInvalidFile, name, err)
	}
	return msgs, nil
}

// validLangCode accepts codes such as "es", "en" or "pt-br": two or three lowercase letters and an
// optional lowercase alphanumeric region of two to eight characters.
func validLangCode(code string) bool {
	base, region, hasRegion := strings.Cut(code, "-")
	if len(base) < 2 || len(base) > 3 || !allIn(base, "abcdefghijklmnopqrstuvwxyz") {
		return false
	}
	if !hasRegion {
		return true
	}
	return len(region) >= 2 && len(region) <= 8 && allIn(region, "abcdefghijklmnopqrstuvwxyz0123456789")
}

// allIn reports whether every byte of s is in set.
func allIn(s, set string) bool {
	for i := range len(s) {
		if !strings.ContainsRune(set, rune(s[i])) {
			return false
		}
	}
	return true
}
