package chrome

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/explore"
)

// CA-EXP-01.1: a login sent by a script is judged by its own answer, not by a later call of the landing page that the
// role cannot make.
func TestEXP01_1_StatusOfASubmissionByScript(t *testing.T) {
	call := func(method string, status int) explore.Request {
		return explore.Request{Method: method, Type: "Fetch", Status: status}
	}
	for _, c := range []struct {
		calls []explore.Request
		want  int
	}{
		{[]explore.Request{call("POST", 200), call("GET", 200), call("GET", 403)}, 200},
		{[]explore.Request{call("POST", 401), call("GET", 200)}, 401},
		{[]explore.Request{call("POST", 303), call("GET", 200)}, 200},
		{[]explore.Request{call("GET", 404)}, 404},
		{nil, 0},
	} {
		l := &eventLog{}
		for _, r := range c.calls {
			l.entries = append(l.entries, entry{req: r})
		}
		assert.Equal(t, c.want, l.lastCallStatus(mark{}), c.calls)
	}
}
