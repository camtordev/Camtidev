package explore_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/explore/exploretest"
	"github.com/camtordev/bunji/internal/model"
)

// failingSite answers HTTP 500 to every submission of a form.
type failingSite struct{ *exploretest.Site }

func (s failingSite) Open(ctx context.Context) (explore.Tab, error) {
	tab, err := s.Site.Open(ctx)
	return failingTab{tab}, err
}

type failingTab struct{ explore.Tab }

func (t failingTab) Probe(ctx context.Context, fills []explore.Fill, submit string) (explore.Page, error) {
	p, err := t.Tab.Probe(ctx, fills, submit)
	p.Status, p.Title, p.Fingerprint, p.Elements = 500, "Traceback", "fp:500", nil
	return p, err
}

// CA-EXP-05.1: the error of a submission is of the action, not of the screen with the form, which would be hidden with
// all its fields (Mybrary, django-ecommerce). The page of the error is not a state of the system.
func TestEXP05_1_FailedSubmissionMarksTheAction(t *testing.T) {
	res, err := explore.New(explore.Deps{Browser: failingSite{formSite()}}).Explore(context.Background(), adminInput())
	require.NoError(t, err)

	assert.Equal(t, explore.StatusFunctional, statusOf(res, "/clientes/nuevo"))
	m := built(t, res)
	id := model.ScreenID("/clientes/nuevo", "GET")
	states := map[string]bool{}
	for _, s := range m.Screens {
		if s.ID == id {
			assert.Equal(t, model.TechOK, s.TechStatus)
		}
	}
	for _, s := range m.States {
		assert.NotEqual(t, "fp:500", s.Fingerprint)
		states[s.ID] = s.Screen == id
	}
	failed := 0
	for _, tr := range m.Transitions {
		if states[tr.From] && tr.Result == model.ResultServerError {
			failed++
			for _, a := range m.Actions {
				if a.ID == tr.Action {
					assert.Equal(t, model.TechError, a.TechStatus)
				}
			}
		}
	}
	assert.NotZero(t, failed)
}
