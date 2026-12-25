package sandbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// CA-EJE-06.1: a secret that turns a service on when it is there is not asked for, since an invented value would send
// the application to that service; one that stops the application without it is, and so is a login provider.
func TestEJE06_1_SecretsThatTurnAServiceOn(t *testing.T) {
	dir := sourceTree(t, map[string]string{"app.js": "if (process.env.STRIPE_SECRET_KEY) {\n" +
		"  stripe = require('stripe')(process.env.STRIPE_SECRET_KEY)\n}\n" +
		"const captcha = process.env.CAPTCHA_SECRET ? on() : off()\n" +
		"process.env.HOOK_SECRET && listen(process.env.HOOK_SECRET)\n" +
		"if (!process.env.JWT_SECRET) {\n  throw new Error('JWT_SECRET')\n}\n" +
		"if (process.env.GOOGLE_CLIENT_ID) use(process.env.GOOGLE_CLIENT_ID)\n"})

	vars, err := sandbox.RequiredVars(dir, ".")

	require.NoError(t, err)
	assert.Equal(t, []sandbox.Var{{Key: "GOOGLE_CLIENT_ID"}, {Key: "JWT_SECRET"}}, vars)
}
