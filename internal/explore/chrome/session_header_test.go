package chrome

import (
	"testing"

	"github.com/chromedp/cdproto/network"
	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.2: a header that a script sets carries a session when its name says so and it has a value; the headers
// against forged requests and the ones of a page without a session do not.
func TestEXP01_2_HeadersThatCarryASession(t *testing.T) {
	for name, tc := range map[string]struct {
		headers network.Headers
		want    bool
	}{
		"bearer":        {network.Headers{"Authorization": "Bearer abc"}, true},
		"own header":    {network.Headers{"x-access-token": "abc"}, true},
		"no session":    {network.Headers{"Authorization": "Bearer null"}, false},
		"scheme only":   {network.Headers{"Authorization": "Bearer "}, false},
		"empty":         {network.Headers{"X-Auth-Token": ""}, false},
		"forgery token": {network.Headers{"X-CSRF-TOKEN": "abc", "X-XSRF-TOKEN": "abc"}, false},
		"plain":         {network.Headers{"Accept": "application/json"}, false},
	} {
		assert.Equal(t, tc.want, sendsSession(tc.headers), name)
	}
}
