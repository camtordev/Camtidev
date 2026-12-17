package cli

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
	"github.com/camtordev/bunji/internal/regen"
	"github.com/camtordev/bunji/internal/review"
)

// regenerateAfterFormChange regenerates the F-LAR model after a change to the customer form: the plan marks the
// customer screens, the new exploration finds the form with another title and the rest is copied.
func regenerateAfterFormChange(t *testing.T, prev *model.Model) *model.Model {
	t.Helper()
	p := regen.Affect([]string{createView}, prev)
	require.False(t, p.Full)
	next := modeltest.FLAR(t)
	create := modeltest.ScreenID(t, next, "/customers/create")
	for i := range next.Screens {
		if next.Screens[i].ID == create {
			next.Screens[i].Title = "New customer (v2)"
		}
	}
	merged, _ := regen.Merge(prev, next, p.Affected)
	require.NoError(t, model.CheckIntegrity(merged))
	return merged
}

// T-MOD-05.2 (deferred to H9, U instead of I): a change to one view keeps the ID of every other screen.
func TestMOD05_2_OtherScreensKeepTheirIDs(t *testing.T) {
	prev := modeltest.FLAR(t)
	merged := regenerateAfterFormChange(t, prev)
	ids := map[string]bool{}
	for _, s := range merged.Screens {
		ids[s.ID] = true
	}
	for _, s := range prev.Screens {
		assert.True(t, ids[s.ID], "%s %s keeps its ID", s.Method, s.Route)
	}
	assert.Len(t, merged.Screens, len(prev.Screens))
}

// T-REV-02.2 and T-REV-02.3 (deferred to H9, U instead of I): after a regeneration an edit on a screen that
// did not change stays as it is; an edit on the changed screen stays and is marked to review.
func TestREV02_2_And_02_3_EditsAfterTheRegeneration(t *testing.T) {
	prev := modeltest.FLAR(t)
	users := modeltest.ScreenID(t, prev, "/users")
	create := modeltest.ScreenID(t, prev, "/customers/create")
	d := review.New()
	require.NoError(t, d.SetText(users, "es", review.TextDescription, "Usuarios del sistema",
		review.Fingerprint(prev, users)))
	require.NoError(t, d.SetText(create, "es", review.TextDescription, "Alta de cliente",
		review.Fingerprint(prev, create)))

	merged := regenerateAfterFormChange(t, prev)
	pub, rep, err := review.Applier{Lang: "es"}.Apply(*merged, d)
	require.NoError(t, err)
	texts := map[string]string{}
	for _, s := range pub.Screens {
		texts[s.ID] = s.Descriptions["es"]
	}
	assert.Equal(t, "Usuarios del sistema", texts[users], "T-REV-02.2: edit intact")
	assert.Equal(t, "Alta de cliente", texts[create], "T-REV-02.3: edit intact")
	assert.Equal(t, []string{create + ".es"}, rep.NeedsReview, "T-REV-02.3: only the changed screen is marked")
}
