package agent_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/agent"
)

const screenDetail = "scr_b84a013b9a3f"

// startGuide asks for the guide of T-AGE-01.1 (dashboard to «cliente creado») in session s.
func startGuide(t *testing.T, f *fixture, s string) []agent.Step {
	t.Helper()
	q := agent.Question{Text: "¿Cómo creo un cliente?", Path: "/dashboard", Session: s}
	f.reply(q, out{Kind: "guide", Target: stateCreated,
		Claims: []claimOut{{Text: "Se crea desde «Nuevo cliente».", Refs: []string{screenCreate}}}})
	ans := f.answer(q)
	require.Len(t, ans.Steps, 3)
	return ans.Steps
}

// TestAGE02_1_TheExpectedPageAdvances covers CA-AGE-02.1: each page that is the one of the next step
// moves the guide forward, up to the end.
func TestAGE02_1_TheExpectedPageAdvances(t *testing.T) {
	f := newFixture(t, nil, "staff")
	steps := startGuide(t, f, "s1")

	p := f.agent.Track(agent.Position{Session: "s1", Path: "/customers", Index: 1})
	assert.Equal(t, agent.ProgressOnTrack, p.Status)
	assert.Equal(t, 1, p.Index)
	assert.Equal(t, steps, p.Steps)

	p = f.agent.Track(agent.Position{Session: "s1", Path: "/customers/create", Index: 1})
	assert.Equal(t, agent.ProgressOnTrack, p.Status)
	assert.Equal(t, 2, p.Index, "the page of a later step moves the guide to that step")

	p = f.agent.Track(agent.Position{Session: "s1", Path: "/customers", Index: 3})
	assert.Equal(t, agent.ProgressDone, p.Status)
	assert.Equal(t, "agent.guide.done", p.Text)
	assert.Equal(t, agent.ProgressNone, f.agent.Track(agent.Position{Session: "s1", Path: "/customers"}).Status)
	assert.Equal(t, agent.ProgressNone, f.agent.Track(agent.Position{Session: "s2", Path: "/customers"}).Status,
		"a session without a guide")
}

// TestAGE02_2_AnotherPageRecomputesTheRoute covers CA-AGE-02.2: at step 2 the client goes to another
// screen and the guide starts again from there.
func TestAGE02_2_AnotherPageRecomputesTheRoute(t *testing.T) {
	f := newFixture(t, nil, "staff")
	startGuide(t, f, "s1")
	p := f.agent.Track(agent.Position{Session: "s1", Path: "/customers/7", Index: 1})
	assert.Equal(t, agent.ProgressRecomputed, p.Status)
	assert.Equal(t, "agent.guide.recomputed", p.Text)
	assert.Equal(t, 0, p.Index)
	require.NotEmpty(t, p.Steps)
	assert.Equal(t, screenDetail, p.Steps[0].Screen, "the new route starts on the current screen")
	assert.Equal(t, "Guardar", p.Steps[len(p.Steps)-1].Name, "and still leads to the target")

	again := f.agent.Track(agent.Position{Session: "s1", Path: p.Steps[1].Route, Index: 1})
	assert.Equal(t, agent.ProgressOnTrack, again.Status, "the new route is the active guide")

	gone := f.agent.Track(agent.Position{Session: "s1", Path: "/no-existe", Index: 1})
	assert.Equal(t, agent.ProgressOnTrack, gone.Status, "a page outside the model leaves the guide waiting")
}

// TestAGE02_3_AClosedGuideIsOffered covers CA-AGE-02.3: after the client closes the guide, the next
// answer offers to resume it, and resuming continues from the page.
func TestAGE02_3_AClosedGuideIsOffered(t *testing.T) {
	f := newFixture(t, nil, "staff")
	startGuide(t, f, "s1")
	assert.Equal(t, agent.ProgressNone,
		f.agent.Track(agent.Position{Session: "s1", Path: "/customers", Index: 1, Abandoned: true}).Status)
	assert.Equal(t, agent.ProgressNone, f.agent.Track(agent.Position{Session: "s1", Path: "/customers"}).Status,
		"a closed guide is not followed")

	q := agent.Question{Text: "¿Para qué sirve esta pantalla?", Path: "/customers", Session: "s1"}
	f.reply(q, out{Kind: "explain", Claims: []claimOut{{Text: "Lista clientes.", Refs: []string{screenCreate}}}})
	ans := f.answer(q)
	assert.True(t, ans.Resume)
	assert.Contains(t, ans.Text, "agent.guide.resume")

	other := agent.Question{Text: "¿Para qué sirve esta pantalla?", Path: "/customers", Session: "s2"}
	f.reply(other, out{Kind: "explain", Claims: []claimOut{{Text: "Lista clientes.", Refs: []string{screenCreate}}}})
	assert.False(t, f.answer(other).Resume, "only the session that closed the guide")

	p := f.agent.Track(agent.Position{Session: "s1", Path: "/customers", Resume: true})
	assert.Equal(t, agent.ProgressOnTrack, p.Status)
	assert.Equal(t, 1, p.Index, "the guide continues from where the client is")

	f.agent.Forget("s1")
	assert.Equal(t, agent.ProgressNone, f.agent.Track(agent.Position{Session: "s1", Path: "/customers"}).Status,
		"a reset drops the guide")
}
