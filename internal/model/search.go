package model

import (
	"cmp"
	"slices"
	"strings"
)

// SearchFeatures implements Query. It scores the visible screens the role may open by the words
// of text found in their title and description in lang, and the flows of the role whose states are
// all visible by their goal in lang. Matching ignores case and Spanish accents. An empty role
// matches every role.
func (x *index) SearchFeatures(text, role, lang string) []Feature {
	words := strings.Fields(fold(text))
	if len(words) == 0 {
		return nil
	}
	var out []Feature
	for _, s := range x.m.Screens {
		if s.Visibility == VisibilityHidden || (role != "" && !allows(s, role)) {
			continue
		}
		if n := score(words, s.Title+" "+s.Descriptions[lang]); n > 0 {
			out = append(out, Feature{Kind: FeatureScreen, ID: s.ID, Text: s.Title, Score: n})
		}
	}
	for _, f := range x.m.Flows {
		if (role != "" && f.Role != role) || !x.flowVisible(f) {
			continue
		}
		if n := score(words, f.Goal[lang]); n > 0 {
			out = append(out, Feature{Kind: FeatureFlow, ID: f.ID, Text: f.Goal[lang], Score: n})
		}
	}
	slices.SortFunc(out, func(a, b Feature) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// flowVisible reports whether every state of the flow is on a visible screen.
func (x *index) flowVisible(f Flow) bool {
	for _, id := range f.Transitions {
		t, ok := x.trans[id]
		if !ok {
			return false
		}
		if _, ok := x.visibleState(t.From); !ok {
			return false
		}
		if _, ok := x.visibleState(t.To); !ok {
			return false
		}
	}
	return true
}

// score counts the words found in haystack.
func score(words []string, haystack string) int {
	h := fold(haystack)
	n := 0
	for _, w := range words {
		if strings.Contains(h, w) {
			n++
		}
	}
	return n
}

// fold lowers the case and removes the Spanish accents.
func fold(s string) string {
	return strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u").
		Replace(strings.ToLower(s))
}
