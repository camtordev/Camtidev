package explore

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-06.1: the same visit with another answer, such as the home page before and after the login, is another
// evidence; the first one keeps its hash. An equal answer is the same evidence.
func TestEXP06_1_SameVisitWithAnotherAnswer(t *testing.T) {
	base, err := url.Parse("http://demo.test")
	require.NoError(t, err)
	r := newRecorder(base)
	get := func(status int) string {
		ev := r.requests("user", "visit /", []Request{{Method: "GET", URL: "http://demo.test/", Status: status}})
		require.Len(t, ev, 1)
		assert.Equal(t, ev[0], r.networkEvidence(ev[0].Ref))
		return ev[0].Ref
	}

	before, after := get(200), get(302)

	assert.NotEqual(t, before, after)
	assert.Equal(t, 200, r.network[before].Request.Status)
	assert.Equal(t, before, get(200))
	assert.Equal(t, after, get(302))
}
