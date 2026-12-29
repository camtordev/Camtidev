package review

import (
	"cmp"
	"slices"

	"github.com/camtordev/bunji/internal/model"
)

// Kinds of pending items (HU-REV-03).
const (
	KindScreenError       = "screen_error"
	KindScreenUnreachable = "screen_unreachable"
	KindDiscrepancy       = "discrepancy"
	KindIntegration       = "integration_unavailable"
	KindEditToReview      = "edit_needs_review"
	KindOrphan            = "orphan_decision"
	// KindModelChange is a screen, field, rule or flow that changed since the previous analysis (HU-REG-04).
	KindModelChange = "model_change"
	// KindRolesAlike are two roles that saw the same everywhere, and KindNoWay the pages that no chain of actions
	// reaches: doubts about the analysis itself.
	KindRolesAlike = "roles_alike"
	KindNoWay      = "screens_without_way"
	// KindPagesAlike are pages that show the same thing at different addresses.
	KindPagesAlike = "pages_alike"
	// KindAreaOfRole is an area of the system that no test user could open.
	KindAreaOfRole = "area_without_role"
	// KindSeederFailed is a seeder of the project that failed: the system was explored with generated data instead.
	KindSeederFailed = "seeder_failed"
)

// Item is one thing the dev should look at before packaging.
type Item struct {
	// ID is "<kind>:<subject>", the ID the dev accepts with bunji review --accept.
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Detail  string `json:"detail,omitempty"`
	// Decided is true when review.yml has a decision on the subject or accepts the item.
	Decided bool `json:"decided"`
}

// NewItem returns an undecided item with its ID.
func NewItem(kind, subject, detail string) Item {
	return Item{ID: kind + ":" + subject, Kind: kind, Subject: subject, Detail: detail}
}

// Pending lists, sorted by ID, the screens with errors, the discrepancies, the unavailable
// integrations, the edits to review and the orphan decisions of m, plus the extra items of other
// stages: unreachable routes, replaced API origins, undeclared processes (CA-REV-03.1).
func (a Applier) Pending(m model.Model, d Decisions, extra []Item) ([]Item, error) {
	_, rep, err := a.Apply(m, d)
	if err != nil {
		return nil, err
	}
	items := slices.Clone(extra)
	for _, s := range m.Screens {
		if s.TechStatus == model.TechError {
			it := NewItem(KindScreenError, s.ID, s.Method+" "+s.Route)
			it.Decided = d.Screens[s.ID].Visibility != ""
			items = append(items, it)
		}
	}
	for _, x := range m.Discrepancies {
		items = append(items, NewItem(KindDiscrepancy, x.ID, x.Reason))
	}
	for _, in := range m.Integrations {
		if !in.Available {
			items = append(items, NewItem(KindIntegration, in.ID, in.Host))
		}
	}
	for _, id := range rep.NeedsReview {
		items = append(items, NewItem(KindEditToReview, id, ""))
	}
	for _, id := range rep.Orphans {
		items = append(items, NewItem(KindOrphan, id, ""))
	}
	for i := range items {
		items[i].Decided = items[i].Decided || slices.Contains(d.Accepted, items[i].ID)
	}
	slices.SortStableFunc(items, func(x, y Item) int { return cmp.Compare(x.ID, y.ID) })
	return slices.CompactFunc(items, func(x, y Item) bool { return x.ID == y.ID }), nil
}

// Undecided returns the items without a decision; packaging warns about them (CA-REV-03.2).
func Undecided(items []Item) []Item {
	return slices.DeleteFunc(slices.Clone(items), func(it Item) bool { return it.Decided })
}
