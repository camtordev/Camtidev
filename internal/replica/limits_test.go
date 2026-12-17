package replica_test

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/replica"
)

// ask sends a question with c and returns the data lines of its events.
func (e *env) ask(c *http.Client, text string) string {
	e.t.Helper()
	resp, err := c.Post(e.server.URL+replica.AskPath, "application/json",
		strings.NewReader(`{"text":"`+text+`","path":"/customers"}`))
	require.NoError(e.t, err)
	defer func() { _ = resp.Body.Close() }()
	var lines []string
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	return strings.Join(lines, "\n")
}

// TestAGE07_1_LimitStopsTheAgent covers CA-AGE-07.1: with a limit of 2 questions per session the third
// gets the message of the limit and the agent, and so the LLM, is asked twice.
func TestAGE07_1_LimitStopsTheAgent(t *testing.T) {
	e := newEnv(t, envOptions{cfg: replica.Config{Agent: replica.AgentCfg{QuestionsPerSession: 2}}})
	c := e.session()
	e.ask(c, "¿cómo creo un cliente?")
	e.ask(c, "¿y cómo lo edito?")
	third := e.ask(c, "¿y cómo lo borro?")
	assert.Contains(t, third, `"kind":"limit"`)
	assert.Contains(t, third, "límite de preguntas de esta sesión")
	assert.Len(t, e.agent.questions(), 2)
	other := e.session()
	assert.NotContains(t, e.ask(other, "¿cómo creo un cliente?"), `"kind":"limit"`, "the limit is per session")
	assert.Contains(t, e.ask(c, "how do I delete it?"), "question limit of this session",
		"the message follows the language of the question")
}

// TestAGE07_2_DailyCounterStartsOverAtMidnight covers CA-AGE-07.2 with a controllable clock.
func TestAGE07_2_DailyCounterStartsOverAtMidnight(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, envOptions{})
	cfg := replica.AgentCfg{QuestionsPerDay: 2}
	e.clock.mu.Lock()
	e.clock.t = time.Date(2026, 11, 1, 23, 59, 0, 0, time.UTC)
	e.clock.mu.Unlock()
	for _, s := range []string{"a", "b"} {
		reached, _, err := e.access.TakeQuestion(ctx, s, cfg)
		require.NoError(t, err)
		require.Equal(t, replica.LimitNone, reached)
	}
	reached, used, err := e.access.TakeQuestion(ctx, "c", cfg)
	require.NoError(t, err)
	assert.Equal(t, replica.LimitDay, reached)
	assert.Equal(t, 2, used)
	e.clock.mu.Lock()
	e.clock.t = e.clock.t.Add(2 * time.Minute)
	e.clock.mu.Unlock()
	reached, used, err = e.access.TakeQuestion(ctx, "c", cfg)
	require.NoError(t, err)
	assert.Equal(t, replica.LimitNone, reached)
	assert.Equal(t, 1, used, "the daily counter starts over at 0 on the new day")
}

// TestAGE09_QuestionsCarryTheSession checks that the replica, not the client, sets the session of a
// question, so the conversation and the usage records of one session never mix with another.
func TestAGE09_QuestionsCarryTheSession(t *testing.T) {
	e := newEnv(t, envOptions{})
	a, b := e.session(), e.session()
	e.ask(a, "hola")
	resp, err := b.Post(e.server.URL+replica.AskPath, "application/json",
		strings.NewReader(`{"text":"hola","path":"/","Session":"robada","session":"robada"}`))
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Eventually(t, func() bool { return len(e.agent.questions()) == 2 }, 5*time.Second, 5*time.Millisecond)
	asked := e.agent.questions()
	assert.NotEmpty(t, asked[0].Session)
	assert.NotEqual(t, asked[0].Session, asked[1].Session)
	assert.NotEqual(t, "robada", asked[1].Session)
}
