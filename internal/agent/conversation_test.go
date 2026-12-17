package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/llm/llmtest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
)

// langKeys is a Translator that answers lang:key, so tests see the language of a fixed message.
type langKeys struct{}

func (langKeys) T(lang, key string, _ ...any) string { return lang + ":" + key }

// newAgent returns an agent over m with the fake provider p and the titles of hidden screens.
func newAgent(t *testing.T, m *model.Model, p *llmtest.Provider, hidden ...string) *agent.Guide {
	t.Helper()
	gw, err := llm.New(llm.Config{Model: "fake-model"}, llm.Deps{Provider: p})
	require.NoError(t, err)
	a, err := agent.New(agent.Config{Role: "staff", Lang: "es"},
		agent.Deps{Model: m, Gateway: gw, Translator: langKeys{}, Hidden: hidden})
	require.NoError(t, err)
	return a
}

func lastAnswer(t *testing.T, a *agent.Guide, q agent.Question) *agent.Answer {
	t.Helper()
	var last agent.Event
	require.NoError(t, a.Ask(context.Background(), q, func(e agent.Event) { last = e }))
	require.Equal(t, agent.EventAnswer, last.Type, "%+v", last)
	return last.Answer
}

// TestAGE09_HistoryPerSession covers CA-AGE-09.1, 09.2 and 09.3: a follow-up carries the previous turn
// of its session as data, a reset forgets it and another session never sees it.
func TestAGE09_HistoryPerSession(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, modeltest.FLAR(t), p)
	first := agent.Question{Text: "¿Cómo creo un cliente?", Path: "/dashboard", Session: "s1"}
	record(t, a, p, first, out{Kind: "explain", Claims: []claimOut{{Text: "Desde «Nuevo cliente».",
		Refs: []string{screenCreate}}}})
	lastAnswer(t, a, first)

	follow := agent.Question{Text: "¿y cómo lo edito?", Path: "/dashboard", Session: "s1"}
	req, err := a.Request(follow)
	require.NoError(t, err)
	assert.Equal(t, "s1", req.Session, "the usage record carries the session (CA-OBS-01.2)")
	assert.Contains(t, req.Messages[0].Content, "<history>")
	assert.Contains(t, req.Messages[0].Content, "Nuevo cliente", "the previous answer goes with the follow-up")

	other, err := a.Request(agent.Question{Text: "¿y cómo lo edito?", Path: "/dashboard", Session: "s2"})
	require.NoError(t, err)
	assert.NotContains(t, other.Messages[0].Content, "<history>", "sessions never share history")

	a.Forget("s1")
	req, err = a.Request(follow)
	require.NoError(t, err)
	assert.NotContains(t, req.Messages[0].Content, "<history>", "a reset forgets the conversation")
}

// TestAGE09_HistoryKeepsTheLastTurns bounds the memory of a session.
func TestAGE09_HistoryKeepsTheLastTurns(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, modeltest.FLAR(t), p, "Reportes de ventas")
	for i := range agent.MaxTurns + 2 {
		q := agent.Question{Text: "¿Dónde están los reportes de ventas? " + strings.Repeat("!", i), Session: "s"}
		lastAnswer(t, a, q)
	}
	req, err := a.Request(agent.Question{Text: "¿y?", Session: "s"})
	require.NoError(t, err)
	assert.Equal(t, agent.MaxTurns, strings.Count(req.Messages[0].Content, `"question"`))
}

// TestAGE06_FixedMessagesFollowTheQuestionLanguage covers the fixed texts of CA-AGE-06.1: they come in
// the language of the question, whatever the language of the deployment.
func TestAGE06_FixedMessagesFollowTheQuestionLanguage(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, modeltest.FLAR(t), p)
	for _, tc := range []struct{ text, lang string }{
		{"How do I export to Excel?", "en"},
		{"¿Cómo exporto a Excel?", "es"},
		{"what is this screen for", "en"},
		{"para qué sirve esta pantalla", "es"},
	} {
		q := agent.Question{Text: tc.text, Path: "/customers"}
		record(t, a, p, q, out{Kind: "unknown"})
		assert.Equal(t, tc.lang+":agent.unknown", lastAnswer(t, a, q).Text, tc.text)
	}
	assert.Equal(t, "es", agent.DetectLang("12345", "es"), "the deployment language when it cannot tell")
}

// TestAGE06_2_LabelsAsShownOnScreen covers CA-AGE-06.2 at the instructions and the data: labels are
// given and named as they are, without translation.
func TestAGE06_2_LabelsAsShownOnScreen(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, modeltest.FLAR(t), p)
	req, err := a.Request(agent.Question{Text: "How do I create a customer?", Path: "/customers/create"})
	require.NoError(t, err)
	assert.Contains(t, req.System, "exact\n   labels as shown on screen, even when they are in another language")
	assert.Contains(t, req.Messages[0].Content, "Guardar", "the Spanish label reaches the LLM as it is")
}

// TestAGE05_1_HiddenScreenIsNotAvailable covers CA-AGE-05.1: a question about a hidden screen gets the
// fixed answer, without calling the LLM, so nothing of the screen is described.
func TestAGE05_1_HiddenScreenIsNotAvailable(t *testing.T) {
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, modeltest.FLAR(t), p, "Reportes de ventas", "abc", "Clientes")
	ans := lastAnswer(t, a, agent.Question{Text: "¿Cómo abro los reportes de ventas?", Path: "/dashboard"})
	assert.Equal(t, agent.KindHidden, ans.Kind)
	assert.Equal(t, "es:agent.hidden", ans.Text)
	assert.Empty(t, ans.Refs)
	assert.Empty(t, ans.Steps)
}

// TestAGE05_2_DevMessageOfAWarningScreen covers CA-AGE-05.2: the answer about a screen with a warning
// carries the message of the dev.
func TestAGE05_2_DevMessageOfAWarningScreen(t *testing.T) {
	m := modeltest.FLAR(t)
	for i := range m.Screens {
		if m.Screens[i].ID == screenCreate {
			m.Screens[i].Visibility = model.VisibilityInDevelopment
			m.Screens[i].DevMessage = map[string]string{"es": "El alta de clientes cambia la próxima semana."}
		}
	}
	p := llmtest.NewProvider("", nil)
	a := newAgent(t, m, p)
	q := agent.Question{Text: "¿Para qué sirve el formulario de cliente?", Path: "/customers/create"}
	record(t, a, p, q, out{Kind: "explain", Claims: []claimOut{{Text: "Crea clientes.", Refs: []string{screenCreate}}}})
	ans := lastAnswer(t, a, q)
	assert.True(t, strings.HasPrefix(ans.Text, "> El alta de clientes cambia la próxima semana."), ans.Text)
	assert.Contains(t, ans.Text, "Crea clientes.")
}

func record(t *testing.T, a *agent.Guide, p *llmtest.Provider, q agent.Question, o out) {
	t.Helper()
	req, err := a.Request(q)
	require.NoError(t, err)
	p.Record(llmtest.Prompt(req.System, req.Messages...), llmtest.Text(mustJSON(t, o)))
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}
