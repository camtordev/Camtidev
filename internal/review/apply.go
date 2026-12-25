package review

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// ErrNoLanguage is returned by Apply when the applier has no language for the messages of the dev.
var ErrNoLanguage = errors.New("review: no language for the messages")

// Applier turns a model and the decisions into the published model.
type Applier struct {
	// Lang is the language of the messages of the dev, the language of the replica.
	Lang string
}

// Report says what Apply did besides changing the model.
type Report struct {
	// Hidden are the screens left out of the published model.
	Hidden []string `json:"hidden"`
	// Withheld are the screens that the dev hid, whatever their method, and Failed the ones hidden by default for their
	// errors. The rest of Hidden are routes that only the code declares.
	Withheld []string `json:"withheld"`
	Failed   []string `json:"failed"`
	// Blocked are the GET screens the dev hid or that were hidden by default for their errors; the
	// replica answers "not available" for their routes (CA-REV-01.3).
	Blocked []model.BlockedRoute `json:"blocked"`
	// NeedsReview are the edited texts, "<id>.<lang>", whose element changed since the edit (CA-REV-02.3).
	NeedsReview []string `json:"needs_review"`
	// Orphans are the decisions whose ID is no longer in the model.
	Orphans []string `json:"orphans"`
}

// Apply returns the published model of m with the decisions d, and its report. It does not change m,
// and the same m and d always give the same result (CA-REV-05.2).
func (a Applier) Apply(m model.Model, d Decisions) (model.Model, Report, error) {
	if a.Lang == "" {
		return model.Model{}, Report{}, ErrNoLanguage
	}
	out, err := clone(&m)
	if err != nil {
		return model.Model{}, Report{}, err
	}
	rep := Report{Hidden: []string{}, Withheld: []string{}, Failed: []string{},
		Blocked: []model.BlockedRoute{}, NeedsReview: []string{}}
	a.applyScreens(out, d, &rep)
	a.applyTexts(out, d, &rep)
	a.applyActions(out, d)
	rep.Orphans = orphans(out, d)
	prune(out, rep.Hidden)
	if err := model.CheckIntegrity(out); err != nil {
		return model.Model{}, Report{}, fmt.Errorf("review: published model: %w", err)
	}
	return *out, rep, nil
}

// clone deep-copies m through its canonical encoding, which also sorts it.
func clone(m *model.Model) (*model.Model, error) {
	data, err := model.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("review: copy model: %w", err)
	}
	out, err := model.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("review: copy model: %w", err)
	}
	return out, nil
}

// applyScreens sets the visibility and the message of each screen. A screen with errors and no
// decision is hidden (CA-REV-01.2), or shown with a warning when it works all the same (D-22).
func (a Applier) applyScreens(m *model.Model, d Decisions, rep *Report) {
	works := working(m)
	for i := range m.Screens {
		s := &m.Screens[i]
		dec, decided := d.Screens[s.ID]
		blocked := false
		switch {
		case decided && dec.Visibility != "":
			s.Visibility = dec.Visibility
			blocked = true
		case s.TechStatus == model.TechError && works[s.ID]:
			s.Visibility = model.VisibilityWarning
		case s.TechStatus == model.TechError:
			s.Visibility = model.VisibilityHidden
			blocked = true
		}
		if dec.Message != "" {
			s.DevMessage = withLang(s.DevMessage, a.Lang, dec.Message)
		}
		if s.Visibility != model.VisibilityHidden {
			continue
		}
		rep.Hidden = append(rep.Hidden, s.ID)
		switch {
		case decided && dec.Visibility != "":
			rep.Withheld = append(rep.Withheld, s.ID)
		case blocked:
			rep.Failed = append(rep.Failed, s.ID)
		}
		if blocked && s.Method == "GET" {
			rep.Blocked = append(rep.Blocked, model.BlockedRoute{Route: s.Route, Method: s.Method, Title: s.Title})
		}
	}
}

// applyTexts replaces the generated texts with the edits of the dev, language by language (CA-REV-02.1).
func (a Applier) applyTexts(m *model.Model, d Decisions, rep *Report) {
	for i := range m.Screens {
		s := &m.Screens[i]
		for lang, t := range d.Screens[s.ID].Texts {
			if t.Description != "" {
				s.Descriptions = withLang(s.Descriptions, lang, t.Description)
			}
			markChanged(m, s.ID, lang, t, rep)
		}
	}
	for i := range m.Fields {
		f := &m.Fields[i]
		for lang, t := range d.Fields[f.ID].Texts {
			if t.Description != "" {
				f.Descriptions = withLang(f.Descriptions, lang, t.Description)
			}
			markChanged(m, f.ID, lang, t, rep)
		}
	}
	for i := range m.Flows {
		f := &m.Flows[i]
		for lang, t := range d.Flows[f.ID].Texts {
			if t.Goal != "" {
				f.Goal = withLang(f.Goal, lang, t.Goal)
			}
			markChanged(m, f.ID, lang, t, rep)
		}
	}
	slices.Sort(rep.NeedsReview)
}

// markChanged lists an edit whose element changed after it was written (CA-REV-02.3).
func markChanged(m *model.Model, id, lang string, t Text, rep *Report) {
	if t.EditedAgainst != "" && t.EditedAgainst != Fingerprint(m, id) {
		rep.NeedsReview = append(rep.NeedsReview, id+"."+lang)
	}
}

// applyActions sets the messages of the dev on the actions (HU-REV-04).
func (a Applier) applyActions(m *model.Model, d Decisions) {
	for i := range m.Actions {
		if dec, ok := d.Actions[m.Actions[i].ID]; ok && dec.Message != "" {
			m.Actions[i].DevMessage = withLang(m.Actions[i].DevMessage, a.Lang, dec.Message)
		}
	}
}

func withLang(texts map[string]string, lang, text string) map[string]string {
	texts = maps.Clone(texts)
	if texts == nil {
		texts = map[string]string{}
	}
	texts[lang] = text
	return texts
}

// orphans returns the sorted IDs of the decisions on entities that are not in m.
func orphans(m *model.Model, d Decisions) []string {
	ids := map[string]bool{}
	for _, s := range m.Screens {
		ids[s.ID] = true
	}
	for _, f := range m.Fields {
		ids[f.ID] = true
	}
	for _, f := range m.Flows {
		ids[f.ID] = true
	}
	for _, a := range m.Actions {
		ids[a.ID] = true
	}
	out := []string{}
	for _, keys := range [][]string{slices.Collect(maps.Keys(d.Screens)), slices.Collect(maps.Keys(d.Fields)),
		slices.Collect(maps.Keys(d.Flows)), slices.Collect(maps.Keys(d.Actions))} {
		for _, id := range keys {
			if !ids[id] {
				out = append(out, id)
			}
		}
	}
	slices.Sort(out)
	return out
}
