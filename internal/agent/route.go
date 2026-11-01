package agent

import (
	"errors"
	"fmt"

	"github.com/camtordev/camtidev/internal/model"
)

// Route errors.
var (
	// errNoCurrent reports a page that is not a visible screen of the model.
	errNoCurrent = errors.New("agent: current page not in the model")
	// errUnknownTarget reports a target that is not a visible screen or state.
	errUnknownTarget = errors.New("agent: unknown target")
)

// route returns the shortest path of the role from the state of the page at path to the target,
// a screen (any of its states) or a state. Steps come only from the graph (CA-AGE-01.1).
func (a *Guide) route(path, target string) ([]model.Step, error) {
	scr, ok := a.graph.screenOf(path)
	if !ok {
		return nil, errNoCurrent
	}
	from, ok := a.graph.currentState(scr.ID, a.roleID, a.cfg.Role)
	if !ok {
		return nil, errNoCurrent
	}
	var targets []model.State
	if st, ok := a.graph.states[target]; ok {
		targets = []model.State{st}
	} else {
		targets = a.graph.byScreen[target]
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("%w: %s", errUnknownTarget, target)
	}
	var best []model.Step
	found := false
	for _, to := range targets {
		if to.Screen == from.Screen && target == to.Screen {
			return nil, nil
		}
		p, err := a.graph.query.ShortestPath(from.ID, to.ID, a.roleID)
		if err != nil {
			continue
		}
		if !found || len(p.Steps) < len(best) {
			best, found = p.Steps, true
		}
	}
	if !found {
		return nil, model.ErrNoPath
	}
	return best, nil
}
