package llm_test

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
)

// epoch is the fixed start of every fake clock.
var epoch = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// rig is a gateway wired to deterministic doubles.
type rig struct {
	gw       *llm.Client
	provider *llmtest.Provider
	clock    *llmtest.Clock
	sleeper  *llmtest.Sleeper
	recorder *llmtest.Recorder
	logs     *bytes.Buffer
}

func newRig(t *testing.T, cfg llm.Config) *rig {
	t.Helper()
	r := &rig{
		clock:    llmtest.NewClock(epoch),
		sleeper:  &llmtest.Sleeper{},
		recorder: &llmtest.Recorder{},
		logs:     &bytes.Buffer{},
	}
	r.provider = llmtest.NewProvider("", r.clock)
	if cfg.Model == "" {
		cfg.Model = "strong-model"
	}
	gw, err := llm.New(cfg, llm.Deps{
		Provider: r.provider,
		Clock:    r.clock,
		Sleeper:  r.sleeper,
		Rand:     llmtest.FixedRand(0.5),
		Logger:   slog.New(slog.NewJSONHandler(r.logs, nil)),
		Recorder: r.recorder,
	})
	require.NoError(t, err)
	r.gw = gw
	return r
}

// userRequest builds a request with one user message.
func userRequest(stage, system, user string) llm.Request {
	return llm.Request{
		Stage:    stage,
		System:   system,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: user}},
	}
}

// noEnv is a LookupEnv that never finds a variable.
func noEnv(string) (string, bool) { return "", false }

// envWith returns a LookupEnv that only knows one variable.
func envWith(name, value string) func(string) (string, bool) {
	return func(n string) (string, bool) {
		if n == name {
			return value, true
		}
		return "", false
	}
}
