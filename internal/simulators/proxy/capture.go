package proxy

import (
	"sync"

	"github.com/camtordev/bunji/internal/simulators/catalog"
)

// Captured is a request a route kept (an SMS sent to the provider, for example).
type Captured struct {
	Simulator string
	Request   catalog.Request
}

// Captures holds the captured requests in order.
type Captures struct {
	mu   sync.Mutex
	list []Captured
	seq  map[string]int
}

// NewCaptures creates an empty store.
func NewCaptures() *Captures { return &Captures{seq: map[string]int{}} }

func (c *Captures) add(sim string, q catalog.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, Captured{Simulator: sim, Request: q})
}

// next returns the counter of a simulator, starting at 1; it makes response ids stable across runs.
func (c *Captures) next(sim string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.seq[sim]++
	return c.seq[sim]
}

// Of returns the requests captured by a simulator.
func (c *Captures) Of(sim string) []Captured {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Captured
	for _, x := range c.list {
		if x.Simulator == sim {
			out = append(out, x)
		}
	}
	return out
}
