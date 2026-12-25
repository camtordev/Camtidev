package cascade

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// HU-EJE-02: when the exact release that the project names cannot be installed, another one of the same minor version
// is tried, once (DigiTechHealth). A failure about something else changes nothing.
func TestEJE02_AnotherReleaseOfTheSameVersion(t *testing.T) {
	rc := recipe.Recipe{Components: []recipe.Component{{Name: "app", Language: "python"}}}
	f := &sandbox.Failure{Stage: sandbox.StageBuild, Component: "app", Log: "#13 2.853 mise ERROR Failed to install " +
		"core:python@3.11.9: GitHub artifact attestations verification failed for python@3.11.9: API error: 403"}

	assert.True(t, (Cascade{}).anotherPatch(context.Background(), &rc, f))
	assert.Equal(t, map[string]string{"RAILPACK_PYTHON_VERSION": "3.11"}, rc.Components[0].BuildEnv)
	assert.False(t, (Cascade{}).anotherPatch(context.Background(), &rc, f), "once")

	f.Log = "ERROR: No matching distribution found for python-magic==3.11.9"
	assert.False(t, (Cascade{}).anotherPatch(context.Background(), &rc, f))
}
