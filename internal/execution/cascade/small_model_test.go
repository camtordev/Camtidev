package cascade_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/llm"
)

// HU-EJE-03 (encargo final, tarea 9): a small model that answers wrong in every way (it copies the example of the
// instructions, writes only its reasoning or a sentence) ends as without a model: Bunji takes its own order, and after
// two answers that are not valid the model is not asked again in the stage.
func TestEJE03_SmallModelThatAnswersWrong(t *testing.T) {
	p := &chooser{answers: []string{`{"choice":"<id of the option>"}`, "<think>gd or intl? I am not sure</think>",
		"I would choose the first option."}}
	guard := llm.NewGuard(gatewayOf(t, p), nil)

	calls := []int{}
	for _, in := range []guided{yarnEngine, pythonVersion, phpDriver} { // each one with several candidates
		calls = append(calls, p.calls)
		guided := cascade.NewGuide(guard, nil, nil)
		got, ok, _ := in.next(t, guided)
		want, wantOK, _ := in.next(t, cascade.NewGuide(nil, nil, nil))
		require.Equal(t, wantOK, ok)
		assert.Equal(t, want, got)
		for _, e := range guided.Entries() {
			assert.Equal(t, cascade.DecidedByBunji, e.DecidedBy)
		}
	}
	assert.Equal(t, calls[2], p.calls, "the third question is not asked")
	assert.Positive(t, calls[2])
}
