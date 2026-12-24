package explore

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
)

// D-19, CA-EXP-05.1: a JavaScript error on most pages is reported once and marks none; one of a few pages, any other
// failure, and any error of an application with few pages still mark their screen and their action.
func TestEXP05_1_ErrorOfTheSharedLayout(t *testing.T) {
	js := func(detail string) Problem { return Problem{Kind: ProblemJSError, Detail: detail} }
	explored := func(pages int) *run {
		r := &run{rec: &recorder{screens: map[string]*screenAcc{}}, failed: map[string][]Problem{
			"go": {js("layout")}, "save": {js("layout"), {Kind: ProblemServerError}}}}
		for i := range pages {
			r.rec.screens[fmt.Sprintf("/%d", i)] = &screenAcc{states: []string{"s"},
				problems: []Problem{js("layout"), js("layout")}}
		}
		r.rec.screens["/0"].problems = append(r.rec.screens["/0"].problems, js("chart"))
		for _, a := range []string{"go", "save", "other"} {
			r.rec.claims = append(r.rec.claims, model.Claim{Subject: a, Predicate: "tech_status", Value: "error"})
		}
		r.settleCommonErrors()
		return r
	}

	r := explored(6)
	assert.Equal(t, []CommonError{{Detail: "layout", Routes: 6, Pages: 6}}, r.report.CommonErrors)
	assert.Equal(t, []Problem{js("chart")}, r.rec.screens["/0"].problems)
	assert.Empty(t, r.rec.screens["/1"].problems)
	assert.Len(t, r.rec.claims, 2, "the action that only met the error of the layout works")

	r = explored(3)
	assert.Empty(t, r.report.CommonErrors)
	assert.Len(t, r.rec.screens["/1"].problems, 2)
	assert.Len(t, r.rec.claims, 3)
}
