package regen_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/regen"
)

const (
	newField = "fld_0000000000aa"
	newRule  = "rul_0000000000aa"
)

// withPhone adds to the customer form a phone field with a required rule.
func withPhone(m *model.Model) *model.Model {
	out := *m
	out.Fields = append(slices.Clone(m.Fields), model.Field{ID: newField, Screen: scrCreate, Name: "phone",
		Required: true, Rules: []string{newRule}})
	out.Rules = append(slices.Clone(m.Rules), model.Rule{ID: newRule, Field: newField, Kind: model.RuleRequired})
	return &out
}

// T-REG-04.1 (U): a field with a required rule added to the form shows in the report, with its screen.
func TestREG04_1_ReportListsTheNewFieldAndRule(t *testing.T) {
	prev := flar(t)
	c, err := regen.Diff("old", prev, withPhone(prev))
	require.NoError(t, err)
	assert.Equal(t, "old", c.Previous)
	assert.Equal(t, []regen.ModelChange{
		{Kind: model.ChangeAdded, Collection: regen.CollectionFields, ID: newField,
			Label: "GET /customers/create · phone"},
		{Kind: model.ChangeAdded, Collection: regen.CollectionRules, ID: newRule,
			Label: "GET /customers/create · phone · required"},
	}, c.Items)
	assert.Equal(t, 1, c.Count(regen.CollectionFields, model.ChangeAdded))
}

// Removed entities keep the label of the previous model; modified ones take the new one. Only screens,
// fields, rules and flows are listed (CA-REG-04.1).
func TestREG04_1_RemovedAndModified(t *testing.T) {
	prev := flar(t)
	next := withoutScreens(prev, func(id string) bool { return id == scrCreate })
	for i := range next.Screens {
		next.Screens[i].Title = "changed"
	}
	c, err := regen.Diff("old", prev, next)
	require.NoError(t, err)
	assert.Positive(t, c.Count(regen.CollectionScreens, model.ChangeRemoved))
	assert.Positive(t, c.Count(regen.CollectionScreens, model.ChangeModified))
	for _, it := range c.Items {
		assert.Contains(t, []string{regen.CollectionScreens, regen.CollectionFields, regen.CollectionRules,
			regen.CollectionFlows}, it.Collection)
		if it.ID == scrCreate {
			assert.Equal(t, model.ChangeRemoved, it.Kind)
			assert.Equal(t, "GET /customers/create", it.Label)
		}
	}
	same, err := regen.Diff("old", prev, flar(t))
	require.NoError(t, err)
	assert.Empty(t, same.Items)
}

func TestREG04_ChangesFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), regen.ChangesFileName)
	want := regen.Changes{FormatVersion: 1, Previous: "old", Items: []regen.ModelChange{
		{Kind: model.ChangeAdded, Collection: regen.CollectionFields, ID: newField, Label: "x"}}}
	require.NoError(t, regen.WriteChanges(file, want))
	got, err := regen.ReadChanges(file)
	require.NoError(t, err)
	assert.Equal(t, want, got)
	_, err = regen.ReadChanges(filepath.Join(t.TempDir(), "none.json"))
	require.Error(t, err)
}
