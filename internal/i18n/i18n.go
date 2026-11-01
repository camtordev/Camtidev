package i18n

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// DefaultFallback is the language used when a message is missing in the requested one.
const DefaultFallback = "es"

// Sentinel errors returned by New.
var (
	// ErrNoLanguages means the file system holds no translation file.
	ErrNoLanguages = errors.New("i18n: no translation files")
	// ErrInvalidFile means a translation file is malformed, nested or badly named.
	ErrInvalidFile = errors.New("i18n: invalid translation file")
	// ErrDuplicateLanguage means two files define the same language.
	ErrDuplicateLanguage = errors.New("i18n: duplicate language")
	// ErrUnknownLanguage means a requested language has no translation file.
	ErrUnknownLanguage = errors.New("i18n: unknown language")
)

// Catalog holds the messages of every available language. It is safe for concurrent reads.
type Catalog struct {
	messages map[string]map[string]string
	fallback string
}

// Option configures New.
type Option func(*options)

type options struct {
	fallback string
}

// WithFallback sets the language used when a message is missing in the requested language.
func WithFallback(lang string) Option {
	return func(o *options) { o.fallback = lang }
}

// New loads every *.yaml and *.yml file at the root of fsys as one language.
func New(fsys fs.FS, opts ...Option) (*Catalog, error) {
	cfg := options{fallback: DefaultFallback}
	for _, opt := range opts {
		opt(&cfg)
	}
	messages, err := loadAll(fsys)
	if err != nil {
		return nil, err
	}
	if _, ok := messages[cfg.fallback]; !ok {
		return nil, fmt.Errorf("%w: fallback %q", ErrUnknownLanguage, cfg.fallback)
	}
	return &Catalog{messages: messages, fallback: cfg.fallback}, nil
}

// T returns the message for key in lang, formatted with args when the message has verbs.
// A missing message falls back to the fallback language and then to the key itself.
func (c *Catalog) T(lang, key string, args ...any) string {
	msg, ok := c.messages[lang][key]
	if !ok {
		msg, ok = c.messages[c.fallback][key]
	}
	if !ok {
		return key
	}
	if len(args) == 0 || !strings.Contains(msg, "%") {
		return msg
	}
	return fmt.Sprintf(msg, args...)
}

// Languages returns the available language codes, sorted.
func (c *Catalog) Languages() []string {
	langs := make([]string, 0, len(c.messages))
	for lang := range c.messages {
		langs = append(langs, lang)
	}
	slices.Sort(langs)
	return langs
}

// Has reports whether lang has a translation file.
func (c *Catalog) Has(lang string) bool {
	_, ok := c.messages[lang]
	return ok
}

// Keys returns the sorted keys defined for lang, or nil when lang is not available.
func (c *Catalog) Keys(lang string) []string {
	msgs, ok := c.messages[lang]
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(msgs))
	for key := range msgs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
