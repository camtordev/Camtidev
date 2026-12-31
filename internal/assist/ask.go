package assist

import (
	"context"
	"sync"
)

// atOnce is how many questions wait for their answer at the same time.
const atOnce = 4

// Serial is implemented by a model that answers one question at a time, such as Files.
type Serial interface{ OneByOne() }

// OneByOne says that the questions have a number, so their order counts.
func (Files) OneByOne() {}

type answer struct {
	text string
	err  error
}

// askAll asks the questions, which do not depend on each other, and returns the answers in the same order.
func askAll(ctx context.Context, m Model, system string, questions []string) []answer {
	out := make([]answer, len(questions))
	free := make(chan struct{}, atOnce)
	if _, ok := m.(Serial); ok {
		free = make(chan struct{}, 1)
	}
	var wg sync.WaitGroup
	for i, q := range questions {
		free <- struct{}{}
		wg.Go(func() {
			defer func() { <-free }()
			if err := ctx.Err(); err != nil {
				out[i].err = err
				return
			}
			out[i].text, out[i].err = m.Ask(ctx, system, q)
		})
	}
	wg.Wait()
	return out
}
