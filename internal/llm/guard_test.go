package llm_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/llm"
)

// answering is a Gateway that answers each request with the next result and keeps what it was asked.
type answering struct {
	results []error
	json    string
	asked   []llm.Request
}

func (a *answering) Complete(_ context.Context, req llm.Request) (llm.Response, error) {
	a.asked = append(a.asked, req)
	err := a.results[min(len(a.asked), len(a.results))-1]
	if err != nil {
		return llm.Response{}, err
	}
	return llm.Response{JSON: []byte(a.json)}, nil
}

var invalid = &llm.OutputError{Cause: errors.New("answer is not JSON")}

// HU-LLM-02 (encargo final, tarea 9): two answers in a row that are not valid turn the model off for that stage, not
// for the others, and a valid answer in between starts the count again.
func TestLLM02_TwoInvalidAnswersTurnTheModelOff(t *testing.T) {
	next := &answering{results: []error{invalid, nil, invalid, invalid}, json: `{}`}
	g := llm.NewGuard(next, nil)
	ask := func(stage string) error {
		_, err := g.Complete(context.Background(), llm.Request{Stage: stage, Messages: []llm.Message{{Content: "x"}}})
		return err
	}
	require.ErrorIs(t, ask("execution"), llm.ErrInvalidOutput)
	require.NoError(t, ask("execution"))
	require.ErrorIs(t, ask("execution"), llm.ErrInvalidOutput)
	require.ErrorIs(t, ask("execution"), llm.ErrInvalidOutput)
	require.ErrorIs(t, ask("execution"), llm.ErrModelOff)
	assert.Len(t, next.asked, 4, "not asked any more in the stage")
	require.ErrorIs(t, ask("explore"), llm.ErrInvalidOutput)
	assert.Len(t, next.asked, 5)
}

// HU-LLM-02 (tarea 9): an answer that keeps a placeholder of the examples of the instructions is refused.
func TestLLM02_AnswerThatCopiesTheExample(t *testing.T) {
	system := `Answer {"look":[{"search":"<text to find>"}]} or {"stop":"..."}`
	for answer, copies := range map[string]bool{`{"look":[{"search":"<text to find>"}]}`: true,
		`{"stop":"..."}`: true, `{"look":[{"search":"bcrypt"}]}`: false} {
		g := llm.NewGuard(&answering{results: []error{nil}, json: answer}, nil)
		_, err := g.Complete(context.Background(), llm.Request{Stage: "ready", System: system,
			Messages: []llm.Message{{Content: "x"}}})
		assert.Equal(t, copies, errors.Is(err, llm.ErrInvalidOutput), answer)
	}
}

// HU-LLM-02 (tarea 9): a short question stays under about 2000 tokens and keeps its beginning, where the cause is.
func TestLLM02_ShortQuestionIsShort(t *testing.T) {
	next := &answering{results: []error{nil}, json: `{}`}
	long := "CAUSE: gd is missing\n" + strings.Repeat("a line of the log\n", 2000)
	_, err := llm.NewGuard(next, nil).Complete(context.Background(), llm.Request{Stage: "s", Tier: llm.TierFast,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: long}}})
	require.NoError(t, err)
	sent := next.asked[0].Messages[0].Content
	assert.LessOrEqual(t, len(sent), 8010)
	assert.True(t, strings.HasPrefix(sent, "CAUSE: gd is missing"))
}
