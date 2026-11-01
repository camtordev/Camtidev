package telemetry_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/telemetry"
)

func TestORQ04_MaskPatterns(t *testing.T) {
	const r = telemetry.Redacted
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"T-ORQ-04.2 provider key literal", "key sk-test-SECRETO used", "key " + r + " used"},
		{"extra anthropic key", "sk-ant-api03-AbCdEf_123", r},
		{"extra bearer token", "Authorization: Bearer eyJhbGciOi.x.y", "Authorization: " + r},
		{"extra AWS access key", "id AKIAIOSFODNN7EXAMPLE end", "id " + r + " end"},
		{"extra github token", "ghp_abcdefghijklmnopqrstuvwxyz0123", r},
		{"extra jwt", "jwt eyJhbGciOiJI.eyJzdWIiOiIx.SflKxwRJSMeKKF2QT4", "jwt " + r},
		{"extra password key=value", "login password=hunter2 ok", "login password=" + r + " ok"},
		{"extra env style key", "DB_PASSWORD=s3cr3t", "DB_PASSWORD=" + r},
		{"extra quoted json value", `{"api_key": "abc def"}`, `{"api_key": ` + r + `}`},
		{"extra colon separator", "client_secret: xyz", "client_secret: " + r},
		{"extra query string", "?access_token=abc&x=1", "?access_token=" + r + "&x=1"},
		{"extra url credentials", "postgres://app:pw@db:5432/x", "postgres://" + r + "@db:5432/x"},
		{
			"extra private key block",
			"-----BEGIN RSA PRIVATE KEY-----\nMIIE\n-----END RSA PRIVATE KEY-----",
			r,
		},
		{"extra token counts are not secrets", "inputTokens=120 outputTokens=30", "inputTokens=120 outputTokens=30"},
		{"extra plain text untouched", "stage explore finished in 3s", "stage explore finished in 3s"},
		{"extra empty", "", ""},
	}
	m := telemetry.NewMasker()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, m.Mask(tc.in))
		})
	}
}

func TestORQ04_IsSecretKey(t *testing.T) {
	m := telemetry.NewMasker()
	for key, want := range map[string]bool{
		"password": true, "DB_PASSWORD": true, "apiKey": true, "access_token": true,
		"Authorization": true, "inputTokens": false, "model": false, "stage": false,
	} {
		t.Run("extra "+key, func(t *testing.T) {
			assert.Equal(t, want, m.IsSecretKey(key))
		})
	}
}
