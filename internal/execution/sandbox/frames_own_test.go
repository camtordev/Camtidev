package sandbox

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EJE-06.3: a trace keeps the first line of the project, however deep it is: it says which variables the library
// that failed was given (Gamezone).
func TestEJE06_3_TraceKeepsTheLineOfTheProject(t *testing.T) {
	const log = "Error: username is required\n    at new Twilio (/app/node_modules/twilio/a.js:1:1)\n" +
		"    at b (/app/node_modules/twilio/b.js:2:2)\n    at c (/app/node_modules/twilio/c.js:3:3)\n" +
		"    at d (/app/node_modules/twilio/d.js:4:4)\n    at Object.<anonymous> (/app/controllers/user.js:9:33)\n" +
		"    at Object.<anonymous> (/app/routes/user.js:2:1)\n"
	got := shortTraces(log)
	assert.Contains(t, got, "/app/controllers/user.js:9:33")
	assert.NotContains(t, got, "/app/routes/user.js")
	assert.NotContains(t, got, "twilio/d.js")
}
