package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-03.2: the bounds of a check, as each engine writes them, are the ones of the generated values; the rows of
// performance_reviews were refused by "rating >= 1 AND rating <= 5" (WorkHub-AI).
func TestDAT03_2_BoundsOfACheck(t *testing.T) {
	for _, clause := range []string{"rating >= 1 AND rating <= 5", "(`rating` between 1 and 5)",
		"CHECK (((rating >= 1) AND (rating <= 5)))", "rating > 0 AND rating < 6",
		"CHECK (((rating >= (1)::numeric) AND (rating <= (5)::numeric)))"} {
		table := Table{Name: "reviews", Columns: []Column{{Name: "rating", Type: "integer"}}}
		applyCheck(&table, clause)
		c := table.Columns[0]
		require.NotNil(t, c.Min, clause)
		require.NotNil(t, c.Max, clause)
		assert.Equal(t, []float64{1, 5}, []float64{*c.Min, *c.Max}, clause)
		for v := range 200 {
			assert.LessOrEqual(t, within(v, c), 5)
			assert.GreaterOrEqual(t, within(float64(v)/3, c), 1.0)
		}
	}
}
