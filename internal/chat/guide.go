package chat

import (
	"cmp"
	"slices"

	"github.com/camtordev/bunji/internal/bto"
)

// guide calculates the steps to a task or to a screen from where the person is, by the shortest way of the map that
// the role can see. The LLM never writes a step.
func (a *Assistant) guide(id string, q Question) []Step {
	r := a.idx.ids[id]
	if r == nil {
		return nil
	}
	target, last := id, []string(nil)
	if r.Kind == "task" {
		target = a.idx.target(r)
		for i, s := range r.Steps { // what is done in the screen itself, after the way to it
			if x := a.idx.ids[s.On]; x != nil && x.Screen == target {
				for _, y := range r.Steps[i:] {
					last = append(last, y.On)
				}
				break
			}
		}
	}
	way, ok := a.way(target, q)
	if !ok && r.Kind == "task" { // Nobody knows where the person is: the way that the map has for the task.
		way = nil
		for _, s := range r.Steps[:len(r.Steps)-len(last)] {
			way = append(way, s.On)
		}
	}
	var out []Step
	for _, on := range append(way, last...) {
		if s, ok := a.step(on); ok {
			out = append(out, s)
		}
	}
	return out
}

// way is the shortest list of elements to press to get to a screen.
func (a *Assistant) way(target string, q Question) ([]string, bool) {
	from := a.screenAt(q.Screen)
	if from == "" {
		from = a.screenAt("/")
	}
	if from == "" {
		return nil, false
	}
	ways := map[string][]string{from: {}}
	for todo := []string{from}; len(todo) > 0; todo = todo[1:] {
		if todo[0] == target {
			return ways[target], true
		}
		for _, e := range a.idx.of[todo[0]] {
			if e.GoesTo == "" || q.Role != "" && len(e.Roles) > 0 && !slices.Contains(e.Roles, "role:"+q.Role) {
				continue
			}
			if _, seen := ways[e.GoesTo]; !seen {
				ways[e.GoesTo] = append(slices.Clone(ways[todo[0]]), e.ID)
				todo = append(todo, e.GoesTo)
			}
		}
	}
	return nil, false
}

func (a *Assistant) step(on string) (Step, bool) {
	x := a.idx.ids[on]
	if x == nil {
		return Step{}, false
	}
	s := Step{On: on}
	if y := a.idx.ids[x.Screen]; y != nil {
		s.Screen = y.Route
	}
	switch {
	case x.Kind == "field":
		s.Text = a.t("chat.step.fill", labelOf(x))
		if len(a.idx.rules[on]) > 0 {
			s.Text += " (" + a.rulesOf(x) + ")"
		}
	case x.Name == "(each record)":
		s.Text = a.t("chat.step.record")
	case x.Confirms:
		s.Text = a.t("chat.step.confirm", x.Name)
	default:
		s.Text = a.t("chat.step.press", x.Name)
	}
	for _, src := range x.Src {
		if src.Capture != "" {
			s.Capture, s.Box = src.Capture, src.Box
			break
		}
	}
	return s, true
}

// rulesOf are the rules of a field in one text.
func (a *Assistant) rulesOf(f *bto.Record) string {
	text := ""
	for i, r := range a.idx.rules[f.ID] {
		if i > 0 {
			text += "; "
		}
		text += a.rule(r)
	}
	return text
}

// screenAt is the screen of a path such as /clients/12.
func (a *Assistant) screenAt(p string) string {
	if p == "" {
		return ""
	}
	best := ""
	for _, r := range a.brain.Records {
		if r.Kind != "screen" {
			continue
		}
		if r.Route == p {
			return r.ID
		}
		if fits(r.Route, p) && (best == "" || cmp.Compare(params(best), params(r.ID)) > 0) {
			best = r.ID
		}
	}
	return best
}
