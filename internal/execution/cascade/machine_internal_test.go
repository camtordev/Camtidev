package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// A database that a build looks for and a warning after which the tool tries again are not failures of the machine.
func TestE98_WhatIsNotTheMachine(t *testing.T) {
	for name, log := range map[string]string{
		"the database of the project": "Error: getaddrinfo EAI_AGAIN postgres\n" +
			"TypeError: fetch failed: getaddrinfo EAI_AGAIN api",
		"npm goes on": "npm warn network retry ECONNRESET registry.npmjs.org\n" +
			"npm error Missing script: \"build\"",
		"pip goes on": "WARNING: Retrying (Retry(total=4)) after connection broken by 'ReadTimeoutError(\"" +
			"HTTPSConnectionPool(host='pypi.org', port=443): Read timed out.\")': /simple/cffi/\n" +
			"fatal error: ffi.h: No such file or directory",
	} {
		_, found := machineFailure(&sandbox.Failure{Stage: sandbox.StageBuild, Log: log})
		assert.False(t, found, name)
	}
	for name, log := range map[string]string{
		"git": "fatal: unable to access 'https://github.com/a/b/': Could not resolve host: github.com",
		"the last attempt of pip": "WARNING: Retrying (Retry(total=0)) after connection broken by " +
			"'NewConnectionError: Failed to establish a new connection': /simple/flask/",
	} {
		_, found := machineFailure(&sandbox.Failure{Stage: sandbox.StageBuild, Log: log})
		assert.True(t, found, name)
	}
}

// A value that the program looks up is never invented, and a server listens at an address that exists.
func TestE95_ValuesWithAMeaning(t *testing.T) {
	for _, name := range []string{"NODE_ENV", "APP_SETTINGS", "DJANGO_SETTINGS_MODULE", "JAVA_HOME", "CACHE_DRIVER"} {
		assert.Empty(t, fictitiousValue(name), name)
	}
	assert.Equal(t, "0.0.0.0", fictitiousValue("HOST"))
	assert.Equal(t, "http://127.0.0.1", fictitiousValue("BETTER_AUTH_URL"))
	assert.Equal(t, "http://bunji-placeholder.invalid", fictitiousValue("PAYMENTS_URL"))
	assert.Equal(t, "0.0.0.0", fictitiousValue("SERVER_HOST"))
	assert.Equal(t, "bunji-placeholder.invalid", fictitiousValue("SMTP_HOST"))
	assert.Equal(t, "/tmp", fictitiousValue("UPLOAD_DIR"))
}
