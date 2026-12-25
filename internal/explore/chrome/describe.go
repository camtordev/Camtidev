package chrome

import (
	"context"
	"errors"
	"sync"

	"github.com/camtordev/bunji/internal/explore"
)

// maxDescribing is how many elements are asked for at once. Each one takes several messages to the browser and back,
// and one by one a page with hundreds of them took longer to read than to load.
const maxDescribing = 16

// describeAll adds the elements of the nodes to the page, in the order of the nodes.
func describeAll(ctx context.Context, nodes []axNode, p *explore.Page) error {
	type described struct {
		element explore.Element
		ok      bool
	}
	found, errs := make([]described, len(nodes)), make([]error, len(nodes))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(maxDescribing, len(nodes)) {
		wg.Go(func() {
			for i := range next {
				found[i].element, found[i].ok, errs[i] = describe(ctx, nodes[i])
			}
		})
	}
	for i := range nodes {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, d := range found {
		if d.ok {
			p.Elements = append(p.Elements, d.element)
		}
	}
	return errors.Join(errs...)
}
