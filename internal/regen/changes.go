package regen

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// ChangesFileName is the file with the changes between the previous model and the new one (HU-REG-04).
const ChangesFileName = "changes.json"

// ChangesFormatVersion is the format version of changes.json.
const ChangesFormatVersion = 1

// Collections of the model that the report of changes lists (CA-REG-04.1).
const (
	CollectionScreens = "screens"
	CollectionFields  = "fields"
	CollectionRules   = "rules"
	CollectionFlows   = "flows"
)

// reported are the collections of the report, in its order.
var reported = []string{CollectionScreens, CollectionFields, CollectionRules, CollectionFlows}

// ModelChange is one screen, field, rule or flow added, removed or modified.
type ModelChange struct {
	Kind       model.ChangeKind `json:"kind"`
	Collection string           `json:"collection"`
	ID         string           `json:"id"`
	// Label names the entity for the dev: the route of a screen, the screen and name of a field, the field and
	// kind of a rule, the goal of a flow.
	Label string `json:"label"`
}

// Changes is the report of changes from the previous analysis.
type Changes struct {
	FormatVersion int `json:"formatVersion"`
	// Previous is the analysis key of the previous analysis; empty when there was none.
	Previous string        `json:"previous,omitempty"`
	Items    []ModelChange `json:"items"`
}

// Count returns how many items of collection changed with kind.
func (c Changes) Count(collection string, kind model.ChangeKind) int {
	n := 0
	for _, it := range c.Items {
		if it.Collection == collection && it.Kind == kind {
			n++
		}
	}
	return n
}

// Diff lists the screens, fields, rules and flows added, removed and modified from prev to next.
func Diff(previous string, prev, next *model.Model) (Changes, error) {
	out := Changes{FormatVersion: ChangesFormatVersion, Previous: previous, Items: []ModelChange{}}
	all, err := model.Compare(prev, next)
	if err != nil {
		return out, fmt.Errorf("regen: compare models: %w", err)
	}
	before, after := newLabels(prev), newLabels(next)
	for _, c := range all {
		if !slices.Contains(reported, c.Collection) {
			continue
		}
		label := after.of(c.ID)
		if c.Kind == model.ChangeRemoved {
			label = before.of(c.ID)
		}
		out.Items = append(out.Items, ModelChange{Kind: c.Kind, Collection: c.Collection, ID: c.ID, Label: label})
	}
	return out, nil
}

// labels names the entities of one model.
type labels map[string]string

func newLabels(m *model.Model) labels {
	l := labels{}
	for _, s := range m.Screens {
		l[s.ID] = strings.TrimSpace(s.Method + " " + s.Route)
	}
	for _, f := range m.Fields {
		l[f.ID] = l[f.Screen] + " · " + f.Name
	}
	for _, r := range m.Rules {
		l[r.ID] = strings.TrimSpace(l[r.Field] + " · " + string(r.Kind) + " " + strings.Join(r.Params, ","))
	}
	for _, f := range m.Flows {
		l[f.ID] = goal(f)
	}
	return l
}

func (l labels) of(id string) string {
	if s, ok := l[id]; ok && s != "" {
		return s
	}
	return id
}

// goal is the goal of a flow in the first language, by code.
func goal(f model.Flow) string {
	for _, lang := range slices.Sorted(maps.Keys(f.Goal)) {
		if f.Goal[lang] != "" {
			return f.Goal[lang]
		}
	}
	return f.ID
}

// WriteChanges writes changes.json.
func WriteChanges(file string, c Changes) error {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("regen: encode changes: %w", err)
	}
	if err := os.WriteFile(file, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("regen: write changes: %w", err)
	}
	return nil
}

// ReadChanges reads changes.json.
func ReadChanges(file string) (Changes, error) {
	var c Changes
	data, err := os.ReadFile(file)
	if err != nil {
		return c, fmt.Errorf("regen: read changes: %w", err)
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("regen: decode changes: %w", err)
	}
	return c, nil
}
