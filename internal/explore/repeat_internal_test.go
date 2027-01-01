package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// What a refused submission says is kept when it belongs to no field, and only in a run to learn from forms.
func TestSayingsOfARefusedForm(t *testing.T) {
	before := Page{Status: 200, Text: []string{"Create reservation", "Room  101"}}
	after := Page{Status: 200, Text: []string{"Create reservation", "Room 101", "Error",
		"The room is  taken on those dates", "Name is required", "12 34 56 78"}}
	rec := ProbeRecord{Kind: string(probeAgainSame),
		Messages: []ProbeMessage{{Field: "name", Text: "Name is required"}}}
	r := &run{data: newDataValues(nil, nil), in: Input{Forms: true}, report: Report{Probes: []ProbeRecord{{}}}}
	r.noteSays(&rec, form{}, before, after)
	assert.Equal(t, []string{"The room is taken on those dates"}, rec.Says)
	assert.Equal(t, rec.Says, r.report.Probes[0].Says)

	rec.Says, r.in.Forms = nil, false
	r.noteSays(&rec, form{}, before, after)
	assert.Empty(t, rec.Says)
}

// Two dates of a form never fall on the same day, whoever proposed them.
func TestDatesOfAFormFollowEachOther(t *testing.T) {
	fields := []Element{{Field: "in"}, {Field: "name"}, {Field: "out"}, {Field: "paid"}}
	values := map[string]string{"in": "2026-03-15", "name": "Ana", "out": "2026-03-15", "paid": "2026-03-20"}
	spreadDates(fields, values)
	assert.Equal(t, map[string]string{"in": "2026-03-15", "name": "Ana", "out": "2026-03-16", "paid": "2026-03-20"},
		values)
}
