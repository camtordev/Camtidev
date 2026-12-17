package cascade_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
)

func TestDetectFindsLoginAndStorageInEnvExample(t *testing.T) {
	src := project(t, map[string]string{
		"package.json": `{"dependencies":{"express":"4.19.2"}}`,
		".env.example": "OIDC_ISSUER=https://accounts.example\nAWS_BUCKET=files\n",
	})
	rep, err := cascade.Detect(src)
	require.NoError(t, err)
	assert.True(t, rep.Login)
	assert.True(t, rep.Storage)
	assert.False(t, rep.Mail)
}
