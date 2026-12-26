package telemetry

import (
	"regexp"
	"strings"
)

// Redacted replaces every masked secret (CA-ORQ-04.2, AM-11).
const Redacted = "[REDACTED]"

// Masker replaces secret-shaped values with Redacted. Build it with NewMasker; it is safe for
// concurrent use.
type Masker struct {
	// valuePatterns match a secret by its own shape.
	valuePatterns []*regexp.Regexp
	// keyValue matches key=value or key: value where the key names a secret; group 1 keeps
	// the key and separator.
	keyValue *regexp.Regexp
	// secretKey matches a whole attribute key that names a secret.
	secretKey *regexp.Regexp
}

// NewMasker compiles the secret patterns: provider API keys (sk-...), bearer tokens, AWS access
// keys, GitHub and Slack tokens, JWTs, private key blocks, URL credentials and key=value pairs
// whose key names a password, secret, token or key.
func NewMasker() *Masker {
	// A key names a secret when one of these words ends it or is followed by a separator, so
	// "access_token" and "DB_PASSWORD" are secret but "inputTokens" is not.
	words := strings.Join([]string{
		"password", "passwd", "secret", "secretkey", "token", "apikey", "api_key", "api-key",
		"access_key", "accesskey", "private_key", "privatekey", "authorization", "credentials?",
		"cookie", "session_key",
	}, "|")
	key := `[a-z0-9_.\-]*(?:` + words + `)(?:[_.\-][a-z0-9_.\-]*)?`
	return &Masker{
		valuePatterns: []*regexp.Regexp{
			regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----[\s\S]*?-----END [A-Z ]*PRIVATE KEY-----`),
			regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{6,}`),
			regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9\-._~+/]+=*`),
			regexp.MustCompile(`\b(?:AKIA|ASIA|AGPA|AIDA|AROA)[0-9A-Z]{16}\b`),
			regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}\b`),
			regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
			regexp.MustCompile(`\bxox[abprs]-[A-Za-z0-9\-]{10,}`),
			regexp.MustCompile(`\beyJ[A-Za-z0-9_\-]{5,}\.[A-Za-z0-9_\-]{5,}\.[A-Za-z0-9_\-]{5,}`),
			regexp.MustCompile(`://[^/\s:@]+:[^/\s@]+@`),
		},
		keyValue: regexp.MustCompile(
			`(?i)(["']?` + key + `["']?\s*[=:]\s*)("[^"]*"|'[^']*'|[^\s&,;"']+)`),
		secretKey: regexp.MustCompile(`(?i)^` + key + `$`),
	}
}

// Mask returns s with every secret-shaped value replaced by Redacted.
func (m *Masker) Mask(s string) string {
	if s == "" {
		return s
	}
	for _, p := range m.valuePatterns {
		s = p.ReplaceAllStringFunc(s, maskValue)
	}
	return m.keyValue.ReplaceAllStringFunc(s, func(match string) string {
		parts := m.keyValue.FindStringSubmatch(match)
		if parts[2] == Redacted || plainValue.MatchString(parts[2]) {
			return match
		}
		return parts[1] + Redacted
	})
}

// plainValue matches a value that is no secret: whether there is one, as in "token present: true".
var plainValue = regexp.MustCompile(`(?i)^(?:true|false|null|none|nil)$`)

// commentLine matches a line of code that is only a comment, in the usual languages.
var commentLine = regexp.MustCompile(`^(?:\d+: )?\s*(?:#|//|/?\*|--|<!--)`)

// MaskCode masks the secrets of source code. There a literal is between quotes, so what is assigned without them is a
// call or a variable, such as password_hash = generate_hash(raw), and says how the program works.
func (m *Masker) MaskCode(s string) string {
	for _, p := range m.valuePatterns {
		s = p.ReplaceAllStringFunc(s, maskValue)
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if commentLine.MatchString(line) {
			lines[i] = m.Mask(line)
			continue
		}
		lines[i] = m.keyValue.ReplaceAllStringFunc(line, func(match string) string {
			parts := m.keyValue.FindStringSubmatch(match)
			if !strings.HasPrefix(parts[2], `"`) && !strings.HasPrefix(parts[2], "'") {
				return match
			}
			return parts[1] + Redacted
		})
	}
	return strings.Join(lines, "\n")
}

// maskValue keeps the URL delimiters of a credential in a URL and redacts the rest.
func maskValue(match string) string {
	if strings.HasPrefix(match, "://") {
		return "://" + Redacted + "@"
	}
	return Redacted
}

// IsSecretKey reports whether an attribute key names a secret, so its whole value is masked.
func (m *Masker) IsSecretKey(key string) bool {
	return m.secretKey.MatchString(key)
}
