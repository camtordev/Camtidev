package llm

import "sync"

// Budget scopes reported in BudgetError.Scope.
const (
	BudgetScopeRun   = "run"
	BudgetScopeStage = "stage"
)

// budget tracks the tokens spent by the run and by each stage (HU-LLM-03).
type budget struct {
	mu     sync.Mutex
	limits Budget
	run    int64
	stages map[string]int64
}

func newBudget(limits Budget) *budget {
	return &budget{limits: limits, stages: map[string]int64{}}
}

// check fails when the run or the stage budget is already reached; the call that crosses a limit
// is allowed because its size is only known from the provider answer (CA-LLM-03.1).
func (b *budget) check(stage string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit := b.limits.RunTokens; limit > 0 && b.run >= limit {
		return &BudgetError{Stage: stage, Scope: BudgetScopeRun, Limit: limit, Used: b.run}
	}
	if limit := b.limits.StageTokens[stage]; limit > 0 && b.stages[stage] >= limit {
		return &BudgetError{Stage: stage, Scope: BudgetScopeStage, Limit: limit, Used: b.stages[stage]}
	}
	return nil
}

// add counts input and output tokens (CA-LLM-03.2).
func (b *budget) add(stage string, u Usage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.run += u.Total()
	b.stages[stage] += u.Total()
}

func (b *budget) spent(stage string) (run, inStage int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.run, b.stages[stage]
}
