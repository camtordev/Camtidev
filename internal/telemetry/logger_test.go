package telemetry_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/telemetry"
	"github.com/camtordev/camtidev/internal/telemetry/telemetrytest"
)

func logTime() time.Time { return time.Date(2026, 11, 1, 10, 30, 0, 0, time.UTC) }

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return telemetry.NewLogger(buf, telemetry.LoggerOptions{
		Level: slog.LevelDebug,
		Clock: telemetrytest.NewClock(logTime()),
	})
}

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m), "line is not valid JSON: %s", line)
		out = append(out, m)
	}
	return out
}

func TestORQ04_StructuredLogLines(t *testing.T) {
	tests := []struct {
		name      string
		log       func(l *slog.Logger)
		wantLevel string
		wantStage string
		wantMsg   string
	}{
		{
			name:      "T-ORQ-04.1 event with stage has date, level, stage and message",
			log:       func(l *slog.Logger) { telemetry.WithStage(l, "explore").Info("stage started") },
			wantLevel: "INFO", wantStage: "explore", wantMsg: "stage started",
		},
		{
			name:      "extra event without stage gets the default stage",
			log:       func(l *slog.Logger) { l.Warn("config missing") },
			wantLevel: "WARN", wantStage: telemetry.DefaultStage, wantMsg: "config missing",
		},
		{
			name:      "extra stage given on the event itself",
			log:       func(l *slog.Logger) { l.Error("boom", slog.String(telemetry.StageKey, "seed")) },
			wantLevel: "ERROR", wantStage: "seed", wantMsg: "boom",
		},
		{
			name:      "extra stage kept at top level when a group is opened",
			log:       func(l *slog.Logger) { l.WithGroup("http").Debug("call", slog.Int("status", 200)) },
			wantLevel: "DEBUG", wantStage: telemetry.DefaultStage, wantMsg: "call",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tc.log(newTestLogger(&buf))
			lines := decodeLines(t, &buf)
			require.Len(t, lines, 1)
			line := lines[0]
			ts, err := time.Parse(time.RFC3339Nano, line[slog.TimeKey].(string))
			require.NoError(t, err)
			assert.True(t, ts.Equal(logTime()))
			assert.Equal(t, tc.wantLevel, line[slog.LevelKey])
			assert.Equal(t, tc.wantStage, line[telemetry.StageKey])
			assert.Equal(t, tc.wantMsg, line[slog.MessageKey])
		})
	}
}

type secretStringer struct{}

func (secretStringer) String() string { return "dsn with password=hunter22" }

func TestORQ04_SecretsMasked(t *testing.T) {
	tests := []struct {
		name   string
		log    func(l *slog.Logger)
		secret string
	}{
		{
			name:   "T-ORQ-04.2 message containing sk-test-SECRETO is masked",
			log:    func(l *slog.Logger) { l.Info("calling provider with key sk-test-SECRETO") },
			secret: "sk-test-SECRETO",
		},
		{
			name:   "extra string attribute value",
			log:    func(l *slog.Logger) { l.Info("request", slog.String("header", "Bearer abc.def-ghi")) },
			secret: "abc.def-ghi",
		},
		{
			name:   "extra attribute whose key names a secret",
			log:    func(l *slog.Logger) { l.Info("config", slog.String("api_key", "plain-value-123")) },
			secret: "plain-value-123",
		},
		{
			name:   "extra error attribute",
			log:    func(l *slog.Logger) { l.Error("failed", slog.Any("err", errors.New("token=abc123xyz"))) },
			secret: "abc123xyz",
		},
		{
			name:   "extra stringer attribute",
			log:    func(l *slog.Logger) { l.Info("db", slog.Any("dsn", secretStringer{})) },
			secret: "hunter22",
		},
		{
			name: "extra attribute inside a group and from With",
			log: func(l *slog.Logger) {
				l.With(slog.String("aws", "AKIAABCDEFGHIJKLMNOP")).
					Info("deploy", slog.Group("env", slog.String("line", "DB_PASSWORD=s3cr3t!")))
			},
			secret: "s3cr3t!",
		},
		{
			name:   "extra struct value",
			log:    func(l *slog.Logger) { l.Info("cfg", slog.Any("cfg", struct{ URL string }{"https://u:pw9@host"})) },
			secret: "pw9",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tc.log(newTestLogger(&buf))
			out := buf.String()
			assert.NotContains(t, out, tc.secret)
			assert.NotContains(t, out, "AKIAABCDEFGHIJKLMNOP")
			assert.Contains(t, out, telemetry.Redacted)
			decodeLines(t, &buf)
		})
	}
}

func TestORQ04_NonSecretsKept(t *testing.T) {
	var buf bytes.Buffer
	newTestLogger(&buf).Info("usage", slog.Int64("inputTokens", 1200), slog.String("model", "claude-x"),
		slog.String("path", "/home/dev/app"))
	line := decodeLines(t, &buf)[0]
	assert.InDelta(t, 1200, line["inputTokens"], 0)
	assert.Equal(t, "claude-x", line["model"])
	assert.Equal(t, "/home/dev/app", line["path"])
}

func TestORQ04_LevelFilter(t *testing.T) {
	var buf bytes.Buffer
	logger := telemetry.NewLogger(&buf, telemetry.LoggerOptions{Stage: "ingest"})
	logger.Debug("hidden")
	logger.Info("shown")
	lines := decodeLines(t, &buf)
	require.Len(t, lines, 1)
	assert.Equal(t, "shown", lines[0][slog.MessageKey])
	assert.Equal(t, "ingest", lines[0][telemetry.StageKey])
}
