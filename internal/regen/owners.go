package regen

import (
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// owners resolves the screen that owns an entity of a model.
type owners struct {
	stateScreen   map[string]string
	elementState  map[string]string
	fieldScreen   map[string]string
	ruleField     map[string]string
	actionElement map[string]string
	transFrom     map[string]string
}

func newOwners(m *model.Model) owners {
	o := owners{stateScreen: map[string]string{}, elementState: map[string]string{}, fieldScreen: map[string]string{},
		ruleField: map[string]string{}, actionElement: map[string]string{}, transFrom: map[string]string{}}
	for _, s := range m.States {
		o.stateScreen[s.ID] = s.Screen
	}
	for _, e := range m.Elements {
		o.elementState[e.ID] = e.State
	}
	for _, f := range m.Fields {
		o.fieldScreen[f.ID] = f.Screen
	}
	for _, r := range m.Rules {
		o.ruleField[r.ID] = r.Field
	}
	for _, a := range m.Actions {
		o.actionElement[a.ID] = a.Element
	}
	for _, t := range m.Transitions {
		o.transFrom[t.ID] = t.From
	}
	return o
}

// screen returns the screen of an entity ID, or "" when the entity belongs to no screen (a role, a
// component, an integration).
func (o owners) screen(id string) string {
	switch {
	case strings.HasPrefix(id, model.PrefixScreen):
		return id
	case strings.HasPrefix(id, model.PrefixState):
		return o.stateScreen[id]
	case strings.HasPrefix(id, model.PrefixElement):
		return o.screen(o.elementState[id])
	case strings.HasPrefix(id, model.PrefixField):
		return o.fieldScreen[id]
	case strings.HasPrefix(id, model.PrefixRule):
		return o.screen(o.ruleField[id])
	case strings.HasPrefix(id, model.PrefixAction):
		return o.screen(o.actionElement[id])
	case strings.HasPrefix(id, model.PrefixTransition):
		return o.screen(o.transFrom[id])
	default:
		return ""
	}
}
