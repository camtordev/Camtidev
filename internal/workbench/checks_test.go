package workbench_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/workbench"
)

// D-25: no proposal of the model turns off a check of security.
func TestEJE03_ChecksStayOn(t *testing.T) {
	for _, text := range []string{"MISE_PYTHON_GITHUB_ATTESTATIONS=false", "NODE_TLS_REJECT_UNAUTHORIZED=0",
		"pip install --trusted-host pypi.org x", "npm config set strict-ssl false", "curl -sk https://x",
		"strict-ssl=false"} {
		assert.True(t, workbench.DisablesChecks("ok", text), text)
	}
	for _, text := range []string{"npm install --ignore-scripts", "DB_SSL=false", "curl -s https://x",
		"PGSSLMODE=disable", "python manage.py migrate --noinput"} {
		assert.False(t, workbench.DisablesChecks(text), text)
	}
}
