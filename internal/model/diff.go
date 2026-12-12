package model

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
)

// ChangeKind is how an entity changed between two models.
type ChangeKind string

// Change kinds.
const (
	ChangeAdded    ChangeKind = "added"    // ChangeAdded is an ID only in the new model.
	ChangeRemoved  ChangeKind = "removed"  // ChangeRemoved is an ID only in the old model.
	ChangeModified ChangeKind = "modified" // ChangeModified is an ID in both with other content.
)

// Change is one entity that differs between two models.
type Change struct {
	Kind       ChangeKind
	Collection string
	ID         string
}

// Compare lists the entities added, removed and modified from prev to next by comparing IDs and
// canonical content (CA-MOD-05.3), sorted by collection order, then ID.
func Compare(prev, next *Model) ([]Change, error) {
	before, err := entitiesByID(prev)
	if err != nil {
		return nil, err
	}
	after, err := entitiesByID(next)
	if err != nil {
		return nil, err
	}
	var out []Change
	for i, name := range collectionNames() {
		for id, a := range after[i] {
			b, ok := before[i][id]
			switch {
			case !ok:
				out = append(out, Change{Kind: ChangeAdded, Collection: name, ID: id})
			case a != b:
				out = append(out, Change{Kind: ChangeModified, Collection: name, ID: id})
			}
		}
		for id := range before[i] {
			if _, ok := after[i][id]; !ok {
				out = append(out, Change{Kind: ChangeRemoved, Collection: name, ID: id})
			}
		}
	}
	order := collectionNames()
	slices.SortFunc(out, func(a, b Change) int {
		return cmp.Or(cmp.Compare(slices.Index(order, a.Collection), slices.Index(order, b.Collection)),
			cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// entitiesByID returns, per collection, the canonical JSON of each entity by ID.
func entitiesByID(m *Model) ([]map[string]string, error) {
	cols := collectionsOf(m)
	out := make([]map[string]string, len(cols))
	for i, c := range cols {
		data, err := canonicalJSON(c.slice)
		if err != nil {
			return nil, err
		}
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return nil, fmt.Errorf("model: compare: %w", err)
		}
		out[i] = make(map[string]string, len(items))
		for _, raw := range items {
			var head struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(raw, &head); err != nil {
				return nil, fmt.Errorf("model: compare: %w", err)
			}
			out[i][head.ID] = string(raw)
		}
	}
	return out, nil
}
