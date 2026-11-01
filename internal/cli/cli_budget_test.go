package cli

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/camtidev/internal/llm"
)

// TestLLM03_1_ExitCodeForBudget checks the CLI side of T-LLM-03.1: a gateway budget cut exits with code 3.
func TestLLM03_1_ExitCodeForBudget(t *testing.T) {
	err := fmt.Errorf("stage explore: %w", llm.ErrBudgetExceeded)
	assert.Equal(t, ExitBudgetExhausted, ExitCodeFor(err))
}
