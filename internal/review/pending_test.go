package review_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/review"
)

func kinds(items []review.Item) map[string]bool {
	out := map[string]bool{}
	for _, it := range items {
		out[it.Kind] = it.Decided
	}
	return out
}

// CA-REV-03.1 at unit level: every kind of pending item is listed, with the extra ones of other stages.
func TestREV03_1_PendingListsEveryKind(t *testing.T) {
	m := modeltest.FLAR(t)
	users := modeltest.ScreenID(t, m, "/users")
	for i := range m.Screens {
		if m.Screens[i].ID == users {
			m.Screens[i].TechStatus = model.TechError
		}
	}
	m.Integrations = append(m.Integrations, model.Integration{ID: "int_1916d4b3994d", Host: "api.pagos.test",
		Kind: model.IntegrationPayments, Available: false})
	d := review.New()
	require.NoError(t, d.SetVisibility("scr_00000000dead", model.VisibilityHidden))
	extra := []review.Item{review.NewItem(review.KindScreenUnreachable, "/oculta", "")}

	items, err := applier().Pending(*m, d, extra)
	require.NoError(t, err)
	got := kinds(items)
	for _, k := range []string{review.KindScreenError, review.KindScreenUnreachable, review.KindDiscrepancy,
		review.KindIntegration, review.KindOrphan} {
		assert.Contains(t, got, k)
	}
	assert.NotEmpty(t, review.Undecided(items))
}

// CA-REV-03.2 at unit level: with a decision or an acceptance for each item nothing is left undecided.
func TestREV03_2_EverythingDecided(t *testing.T) {
	m := modeltest.FLAR(t)
	d := review.New()
	items, err := applier().Pending(*m, d, nil)
	require.NoError(t, err)
	for _, it := range items {
		d.Accept(it.ID)
	}
	items, err = applier().Pending(*m, d, nil)
	require.NoError(t, err)
	assert.Empty(t, review.Undecided(items))

	m2 := modeltest.FLAR(t)
	m2.Discrepancies = nil
	items, err = applier().Pending(*m2, review.New(), nil)
	require.NoError(t, err)
	assert.Empty(t, items, "a model without problems has nothing pending")
}
