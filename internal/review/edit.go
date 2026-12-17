package review

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// ErrUnknownTarget is returned when an edit names an ID or a text field the decisions cannot hold.
var ErrUnknownTarget = errors.New("review: unknown target")

// Text fields that an edit can set.
const (
	TextDescription = "description"
	TextGoal        = "goal"
)

// normalized returns d with the version set, empty entries removed and the accepted IDs sorted.
func (d Decisions) normalized() Decisions {
	d.Version = Version
	d.Screens = maps.Clone(d.Screens)
	maps.DeleteFunc(d.Screens, func(_ string, s ScreenDecision) bool {
		return s.Visibility == "" && s.Message == "" && len(s.Texts) == 0
	})
	d.Fields = maps.Clone(d.Fields)
	maps.DeleteFunc(d.Fields, func(_ string, t TextsDecision) bool { return len(t.Texts) == 0 })
	d.Flows = maps.Clone(d.Flows)
	maps.DeleteFunc(d.Flows, func(_ string, t TextsDecision) bool { return len(t.Texts) == 0 })
	d.Accepted = slices.Compact(slices.Sorted(slices.Values(d.Accepted)))
	if len(d.Accepted) == 0 {
		d.Accepted = nil
	}
	return d
}

// SetVisibility records the visibility of a screen (HU-REV-01).
func (d *Decisions) SetVisibility(id string, v model.Visibility) error {
	if !strings.HasPrefix(id, model.PrefixScreen) {
		return fmt.Errorf("%w: %q is not a screen", ErrUnknownTarget, id)
	}
	switch v {
	case model.VisibilityVisible, model.VisibilityWarning, model.VisibilityInDevelopment, model.VisibilityHidden:
	default:
		return fmt.Errorf("%w: visibility %q", ErrUnknownTarget, v)
	}
	if d.Screens == nil {
		d.Screens = map[string]ScreenDecision{}
	}
	s := d.Screens[id]
	s.Visibility = v
	d.Screens[id] = s
	return nil
}

// SetMessage records the message of the dev on a screen or an action (HU-REV-04); an empty message
// removes it.
func (d *Decisions) SetMessage(id, msg string) error {
	switch {
	case strings.HasPrefix(id, model.PrefixScreen):
		if d.Screens == nil {
			d.Screens = map[string]ScreenDecision{}
		}
		s := d.Screens[id]
		s.Message = msg
		d.Screens[id] = s
	case strings.HasPrefix(id, model.PrefixAction):
		if d.Actions == nil {
			d.Actions = map[string]ActionDecision{}
		}
		if msg == "" {
			delete(d.Actions, id)
			return nil
		}
		d.Actions[id] = ActionDecision{Message: msg}
	default:
		return fmt.Errorf("%w: %q is not a screen nor an action", ErrUnknownTarget, id)
	}
	return nil
}

// SetText records the text of a screen or field description, or of a flow goal, in one language.
// fingerprint is the current fingerprint of the element (see Fingerprint).
func (d *Decisions) SetText(id, lang, field, text, fingerprint string) error {
	t := Text{EditedAgainst: fingerprint}
	switch {
	case strings.HasPrefix(id, model.PrefixScreen) && field == TextDescription:
		t.Description = text
		if d.Screens == nil {
			d.Screens = map[string]ScreenDecision{}
		}
		s := d.Screens[id]
		s.Texts = withText(s.Texts, lang, t)
		d.Screens[id] = s
	case strings.HasPrefix(id, model.PrefixField) && field == TextDescription:
		t.Description = text
		d.Fields = withTexts(d.Fields, id, lang, t)
	case strings.HasPrefix(id, model.PrefixFlow) && field == TextGoal:
		t.Goal = text
		d.Flows = withTexts(d.Flows, id, lang, t)
	default:
		return fmt.Errorf("%w: %s.%s.%s", ErrUnknownTarget, id, lang, field)
	}
	return nil
}

func withText(texts map[string]Text, lang string, t Text) map[string]Text {
	if texts == nil {
		texts = map[string]Text{}
	}
	texts[lang] = t
	return texts
}

func withTexts(m map[string]TextsDecision, id, lang string, t Text) map[string]TextsDecision {
	if m == nil {
		m = map[string]TextsDecision{}
	}
	e := m[id]
	e.Texts = withText(e.Texts, lang, t)
	m[id] = e
	return m
}

// Accept records that the dev reviewed a pending item and accepts it as it is (CA-REV-03.2).
func (d *Decisions) Accept(id string) {
	if !slices.Contains(d.Accepted, id) {
		d.Accepted = append(d.Accepted, id)
	}
}
