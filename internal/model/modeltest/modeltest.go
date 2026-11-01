// Package modeltest has test helpers for the model: the hand-made F-LAR model of
// testdata/fixtures/f-lar (D-04) and lookups by name.
package modeltest

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/model"
)

// FLARDir returns the absolute path of testdata/fixtures/f-lar.
func FLARDir(t testing.TB) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok, "cannot locate modeltest")
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "testdata", "fixtures", "f-lar")
}

// FLARBytes returns the bytes of the hand-made F-LAR model.json.
func FLARBytes(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(FLARDir(t), "model.json"))
	require.NoError(t, err)
	return data
}

// FLAR decodes and validates the hand-made F-LAR model.
func FLAR(t testing.TB) *model.Model {
	t.Helper()
	m, err := model.Decode(FLARBytes(t))
	require.NoError(t, err)
	return m
}

// FLARResources returns the source copy, evidence folder and evidence index of the F-LAR model.
func FLARResources(t testing.TB) model.Resources {
	t.Helper()
	dir := filepath.Join(FLARDir(t), "model-resources")
	idx, err := model.ReadEvidenceIndex(t.Context(), dir)
	require.NoError(t, err)
	return model.Resources{
		SourceDir: filepath.Join(dir, "source"), EvidenceDir: filepath.Join(dir, model.EvidenceDirName), Index: idx,
	}
}

// StateID returns the ID of the state with that name, failing the test if there is none.
func StateID(t testing.TB, m *model.Model, name string) string {
	t.Helper()
	for _, s := range m.States {
		if s.Name == name {
			return s.ID
		}
	}
	require.Failf(t, "unknown state", "no state named %q", name)
	return ""
}

// RoleID returns the ID of the role with that name, failing the test if there is none.
func RoleID(t testing.TB, m *model.Model, name string) string {
	t.Helper()
	for _, r := range m.Roles {
		if r.Name == name {
			return r.ID
		}
	}
	require.Failf(t, "unknown role", "no role named %q", name)
	return ""
}

// ScreenID returns the ID of the screen with that route, failing the test if there is none.
func ScreenID(t testing.TB, m *model.Model, route string) string {
	t.Helper()
	for _, s := range m.Screens {
		if s.Route == route {
			return s.ID
		}
	}
	require.Failf(t, "unknown screen", "no screen with route %q", route)
	return ""
}

// Hide returns a copy of m with the screen of that route hidden.
func Hide(t testing.TB, m *model.Model, route string) *model.Model {
	t.Helper()
	id := ScreenID(t, m, route)
	out := *m
	out.Screens = append([]model.Screen(nil), m.Screens...)
	for i := range out.Screens {
		if out.Screens[i].ID == id {
			out.Screens[i].Visibility = model.VisibilityHidden
		}
	}
	return &out
}
