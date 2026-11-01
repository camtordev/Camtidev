package model

import (
	"fmt"
	"strings"
)

// CheckIntegrity verifies that every ID is unique and matches its natural key, and that every
// reference points to an entity of the right collection. It returns ErrIntegrity listing each
// problem, also wrapping ErrCollision when two natural keys share an ID.
func CheckIntegrity(m *Model) error {
	c := &integrity{ids: map[string]bool{}}
	c.checkKeys(m)
	c.checkEntities(m)
	c.checkGraph(m)
	c.checkLinks(m)
	switch {
	case len(c.problems) == 0:
		return nil
	case c.collision:
		return fmt.Errorf("%w: %w: %s", ErrIntegrity, ErrCollision, strings.Join(c.problems, "; "))
	default:
		return fmt.Errorf("%w: %s", ErrIntegrity, strings.Join(c.problems, "; "))
	}
}

type integrity struct {
	ids       map[string]bool
	problems  []string
	collision bool
}

func (c *integrity) fail(format string, args ...any) {
	c.problems = append(c.problems, fmt.Sprintf(format, args...))
}

// checkKeys indexes every ID and reports mismatches with the natural key, duplicates and
// collisions.
func (c *integrity) checkKeys(m *Model) {
	seen := map[string]string{}
	for _, k := range keysOf(m) {
		id, want := *k.id, k.want()
		if id != want {
			c.fail("ID %q does not match its natural key (%s)", id, want)
		}
		if prev, ok := seen[want]; ok {
			if prev != k.natural() {
				c.collision = true
				c.fail("ID %s collides between two natural keys", want)
			} else {
				c.fail("duplicate entity %s", want)
			}
		}
		seen[want] = k.natural()
		c.ids[id] = true
	}
}

// ref reports a reference that is missing, of the wrong kind or dangling; optional allows "".
func (c *integrity) ref(owner, field, id, prefix string, optional bool) {
	if id == "" && optional {
		return
	}
	if !strings.HasPrefix(id, prefix) || !c.ids[id] {
		c.fail("%s.%s: unknown %s reference %q", owner, field, prefix, id)
	}
}

func (c *integrity) refs(owner, field string, ids []string, prefix string) {
	for _, id := range ids {
		c.ref(owner, field, id, prefix, false)
	}
}

func (c *integrity) checkEntities(m *Model) {
	for _, e := range m.Screens {
		c.refs(e.ID, "roles", e.Roles, PrefixRole)
		c.refs(e.ID, "facts", e.Facts, PrefixFact)
	}
	for _, e := range m.States {
		c.ref(e.ID, "screen", e.Screen, PrefixScreen, false)
		c.ref(e.ID, "screenshot", e.Screenshot, PrefixEvidence, true)
	}
	for _, e := range m.Elements {
		c.ref(e.ID, "state", e.State, PrefixState, false)
	}
	for _, e := range m.Fields {
		c.ref(e.ID, "screen", e.Screen, PrefixScreen, false)
		c.ref(e.ID, "element", e.Element, PrefixElement, true)
		c.refs(e.ID, "rules", e.Rules, PrefixRule)
		c.refs(e.ID, "facts", e.Facts, PrefixFact)
	}
	for _, e := range m.Rules {
		c.ref(e.ID, "field", e.Field, PrefixField, false)
		c.refs(e.ID, "facts", e.Facts, PrefixFact)
	}
	for _, e := range m.Actions {
		c.ref(e.ID, "element", e.Element, PrefixElement, false)
		c.refs(e.ID, "facts", e.Facts, PrefixFact)
	}
}

func (c *integrity) checkGraph(m *Model) {
	for _, e := range m.Transitions {
		c.ref(e.ID, "from", e.From, PrefixState, false)
		c.ref(e.ID, "action", e.Action, PrefixAction, false)
		c.ref(e.ID, "to", e.To, PrefixState, false)
		c.ref(e.ID, "role", e.Role, PrefixRole, false)
	}
	for _, e := range m.Flows {
		c.ref(e.ID, "role", e.Role, PrefixRole, false)
		c.refs(e.ID, "transitions", e.Transitions, PrefixTransition)
	}
}

// checkLinks verifies facts and discrepancies: every fact has evidence and a known origin
// (CA-MOD-02.1) and a subject in the model.
func (c *integrity) checkLinks(m *Model) {
	for _, f := range m.Facts {
		if !c.ids[f.Subject] {
			c.fail("%s.subject: unknown entity %q", f.ID, f.Subject)
		}
		if len(f.Evidence) == 0 || f.Origin.Rank() == 0 {
			c.fail("%s: %v", f.ID, ErrNoEvidence)
		}
		c.refs(f.ID, "evidence", f.Evidence, PrefixEvidence)
	}
	for _, d := range m.Discrepancies {
		c.refs(d.ID, "facts", d.Facts, PrefixFact)
	}
}
