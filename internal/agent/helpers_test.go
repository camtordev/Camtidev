package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/agent"
	"github.com/camtordev/camtidev/internal/llm"
	"github.com/camtordev/camtidev/internal/llm/llmtest"
	"github.com/camtordev/camtidev/internal/model"
	"github.com/camtordev/camtidev/internal/model/modeltest"
)

// keys is a Translator that answers the key and its arguments, so tests assert on the key.
type keys struct{}

func (keys) T(_, key string, args ...any) string {
	if len(args) == 0 {
		return key
	}
	parts := []string{key}
	for _, a := range args {
		parts = append(parts, fmt.Sprint(a))
	}
	return strings.Join(parts, "|")
}

// fixture is an agent over a model with a fake LLM provider.
type fixture struct {
	t        *testing.T
	m        *model.Model
	provider *llmtest.Provider
	agent    *agent.Guide
}

func newFixture(t *testing.T, m *model.Model, role string) *fixture {
	t.Helper()
	if m == nil {
		m = modeltest.FLAR(t)
	}
	p := llmtest.NewProvider("", nil)
	gw, err := llm.New(llm.Config{Model: "fake-model"}, llm.Deps{Provider: p})
	require.NoError(t, err)
	a, err := agent.New(agent.Config{Role: role, Lang: "es"}, agent.Deps{Model: m, Gateway: gw, Translator: keys{}})
	require.NoError(t, err)
	return &fixture{t: t, m: m, provider: p, agent: a}
}

// reply records the LLM output for the first request of q.
func (f *fixture) reply(q agent.Question, out any) llm.Request {
	f.t.Helper()
	req, err := f.agent.Request(q)
	require.NoError(f.t, err)
	data, err := json.Marshal(out)
	require.NoError(f.t, err)
	f.provider.Record(llmtest.Prompt(req.System, req.Messages...), llmtest.Text(string(data)))
	return req
}

// ask runs q and returns its events.
func (f *fixture) ask(q agent.Question) ([]agent.Event, error) {
	var events []agent.Event
	err := f.agent.Ask(context.Background(), q, func(e agent.Event) { events = append(events, e) })
	return events, err
}

// answer runs q and returns the final answer, failing when there is none.
func (f *fixture) answer(q agent.Question) *agent.Answer {
	f.t.Helper()
	events, err := f.ask(q)
	require.NoError(f.t, err)
	require.NotEmpty(f.t, events)
	last := events[len(events)-1]
	require.Equal(f.t, agent.EventAnswer, last.Type, "%+v", last)
	return last.Answer
}

// appData decodes the <app_data> block of a request.
func appData(t *testing.T, req llm.Request) map[string]any {
	t.Helper()
	content := req.Messages[0].Content
	_, rest, ok := strings.Cut(content, "<app_data>\n")
	require.True(t, ok)
	body, _, ok := strings.Cut(rest, "\n</app_data>")
	require.True(t, ok)
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &out))
	return out
}

type claimOut struct {
	Text string   `json:"text"`
	Refs []string `json:"refs,omitempty"`
}

type out struct {
	Kind   string            `json:"kind"`
	Tool   map[string]string `json:"tool,omitempty"`
	Target string            `json:"target,omitempty"`
	Claims []claimOut        `json:"claims,omitempty"`
}

func assistant(content string) llm.Message {
	return llm.Message{Role: llm.RoleAssistant, Content: content}
}
