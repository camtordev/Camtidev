package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/execution/recipe"
)

// TestEJE08_3_PendingListsHardcodedURL: a hardcoded API origin that was replaced in the compiled files becomes a
// pending item for the review (CA-EJE-08.3); the same-origin marker does not.
func TestEJE08_3_PendingListsHardcodedURL(t *testing.T) {
	dir := t.TempDir()
	rc := recipe.Recipe{Components: []recipe.Component{
		{Name: "frontend", StripOrigins: []string{"http://localhost:3000"}},
		{Name: "other", StripOrigins: []string{"http://camtidev-same-origin.invalid"}},
	}}

	require.NoError(t, writePending(dir, rc))

	data, err := os.ReadFile(filepath.Join(dir, PendingFile))
	require.NoError(t, err)
	var items []PendingItem
	require.NoError(t, json.Unmarshal(data, &items))
	assert.Equal(t, []PendingItem{{Type: "hardcoded_api_url", Component: "frontend", Detail: "http://localhost:3000"}},
		items)
}

// TestEJE08_3_PendingIsEmptyListWithoutReplacements: the artifact always exists, so later stages can read it.
func TestEJE08_3_PendingIsEmptyListWithoutReplacements(t *testing.T) {
	dir := t.TempDir()

	require.NoError(t, writePending(dir, recipe.Recipe{}))

	data, err := os.ReadFile(filepath.Join(dir, PendingFile))
	require.NoError(t, err)
	assert.JSONEq(t, "[]", string(data))
}
