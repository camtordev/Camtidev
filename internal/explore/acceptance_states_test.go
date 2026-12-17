//go:build acceptance

package explore_test

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/model"
)

var adminDemo struct {
	once sync.Once
	res  *explore.Result
}

// demoAdmin explores F-DEMO with the admin role only and shares the result: the states of one role
// are counted without the variants of the other.
func demoAdmin(t *testing.T) *explore.Result {
	t.Helper()
	f := start(t, "f-demo")
	adminDemo.once.Do(func() {
		roles := seedUsers(t, f, demoRoles()[:1])
		adminDemo.res = exploreFixture(t, f, explore.Input{Roles: roles})
	})
	require.NotNil(t, adminDemo.res)
	return adminDemo.res
}

// screenStates returns the states of the screen of route with kind; an empty kind means any.
func screenStates(res *explore.Result, route string, kind model.StateKind) []model.State {
	screen := model.ScreenID(route, "GET")
	var out []model.State
	for _, s := range res.Model.Entities.States {
		if s.Screen == screen && (kind == "" || s.Kind == kind) {
			out = append(out, s)
		}
	}
	return out
}

// TestEXP02_1_PanelModalAndTabs (T-EXP-02.1): on F-DEMO /panel the modal and the two tabs are 3
// states besides the page.
func TestEXP02_1_PanelModalAndTabs(t *testing.T) {
	res := demoAdmin(t)
	assert.Len(t, screenStates(res, "/panel", model.StateModal), 1)
	assert.Len(t, screenStates(res, "/panel", model.StateTab), 2)
	assert.Len(t, screenStates(res, "/panel", model.StatePage), 1)
	assert.Len(t, screenStates(res, "/panel", ""), 4)
}

// TestEXP02_2_DetailsAreOneState (T-EXP-02.2): the detail of the 20 customers, which differ only in
// their data, is one state.
func TestEXP02_2_DetailsAreOneState(t *testing.T) {
	res := demoAdmin(t)
	assert.Len(t, screenStates(res, "/clientes/{id}", model.StatePage), 1)
}

// TestEXP02_4_EveryStateHasIncomingTransition (T-EXP-02.4): every state except the initial one, the
// login form, is reached by at least one transition.
func TestEXP02_4_EveryStateHasIncomingTransition(t *testing.T) {
	res := demoAdmin(t)
	incoming := map[string]bool{}
	for _, tr := range res.Model.Entities.Transitions {
		incoming[tr.To] = true
	}
	login := model.ScreenID("/login", "GET")
	for _, s := range res.Model.Entities.States {
		if s.Screen == login {
			continue
		}
		assert.True(t, incoming[s.ID], "state %s of %s (%s) has no incoming transition", s.ID, s.Screen, s.Kind)
	}
}

// TestEXP08_1_MaxFiveStatesFDemo (T-EXP-08.1): with a maximum of 5 states F-DEMO stops at 5 and the
// report and the pending list are present.
func TestEXP08_1_MaxFiveStatesFDemo(t *testing.T) {
	f := start(t, "f-demo")
	res := exploreFixture(t, f, explore.Input{Roles: seedUsers(t, f, demoRoles()),
		Limits: explore.Limits{MaxStates: 5}})
	assert.Equal(t, explore.StopMaxStates, res.Report.Stopped)
	assert.Len(t, res.Model.Entities.States, 5)
	assert.NotEmpty(t, res.Report.Coverage)
	list := res.Report.PendingList()
	assert.NotEmpty(t, len(list.Visits)+len(list.Clicks))
}
