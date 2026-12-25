package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.2: a page for visitors that sends the users to a home that is not there any more is still one; a page that
// itself does not exist is not (crud_application).
func TestEXP01_2_SentToAMissingHome(t *testing.T) {
	r := &run{report: Report{Logins: []Login{{Role: "user", OK: true}}}}

	assert.True(t, r.guestOnly("user", "/register", Page{Status: 404, URL: "http://h/home"}))
	assert.False(t, r.guestOnly("user", "/register", Page{Status: 404, URL: "http://h/register"}))
	assert.False(t, r.guestOnly("user", "/register", Page{Status: 403, URL: "http://h/home"}))
	assert.True(t, r.guestOnly("user", "/register", Page{Status: 200, URL: "http://h/home"}))
}
