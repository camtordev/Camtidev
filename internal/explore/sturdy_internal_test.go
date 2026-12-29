package explore

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stillTab struct{ Tab }

type lookingTab struct{ Tab }

func (lookingTab) Look(context.Context) (Page, error) { return Page{URL: "later"}, nil }

// CA-EXP-01.1: the tab that outlives its browser reads its page again as the one inside, when that one can.
func TestEXP01_1_SturdyTabLooksAgain(t *testing.T) {
	page, err := (&sturdyTab{tab: lookingTab{}}).Look(context.Background())
	require.NoError(t, err)
	assert.Equal(t, "later", page.URL)

	_, err = (&sturdyTab{tab: stillTab{}}).Look(context.Background())
	assert.ErrorIs(t, err, errNoLook)
}
