package seed_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed"
)

// mongooseSystem is a web component whose Node answers with one empty collection; without answer, its models fail.
type mongooseSystem struct {
	fakeSystem
	answer bool
	steps  []string
}

func (m *mongooseSystem) Exec(ctx context.Context, comp string, env map[string]string, cmd ...string) (string, error) {
	if cmd[0] != "node" {
		m.steps = append(m.steps, strings.Join(cmd, " "))
		return m.fakeSystem.Exec(ctx, comp, env, cmd...)
	}
	m.steps = append(m.steps, env["BUNJI_STEP"])
	switch {
	case !m.answer:
		return "\nbunji-mongoose:{\"error\":\"mongoose is not installed in /app\"}\n", nil
	case env["BUNJI_STEP"] == "describe":
		return "\nbunji-mongoose:{\"models\":[{\"name\":\"Tag\",\"collection\":\"tags\",\"fields\":[" +
			"{\"name\":\"label\",\"kind\":\"string\",\"required\":true}]}]}\n", nil
	}
	return "\nbunji-mongoose:{\"results\":[{\"inserted\":2}]}\n", nil
}

func mongooseSrc(t *testing.T, folder string) string {
	t.Helper()
	src := t.TempDir()
	dir := filepath.Join(src, folder)
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"),
		[]byte(`{"scripts":{"seed":"x"},"dependencies":{"mongoose":"^5"}}`), 0o600))
	return src
}

// CA-DAT-02.1 and CA-DAT-03.5: the empty collections are filled after the seed script of the project, also when the
// server is in a folder of the repository; without Synthetic nothing is generated.
func TestDAT03_CollectionsAreFilledAfterTheSeedScript(t *testing.T) {
	sys := &mongooseSystem{fakeSystem: fakeSystem{framework: "express"}, answer: true}
	in := seed.Input{System: sys, SrcDir: mongooseSrc(t, ""), Synthetic: &seed.Synthetic{Seed: 1, Rows: 2}}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, []string{"sh -c npm run seed", "describe", "insert"}, sys.steps)
	require.NotNil(t, rep.Synthetic)
	assert.Equal(t, "tags", rep.Synthetic.Tables[0].Name)
	assert.Equal(t, 2, rep.Synthetic.Tables[0].Rows)
	assert.Empty(t, rep.Warnings)

	sys.steps, in.SrcDir = nil, mongooseSrc(t, "packages/api")
	_, err = seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	assert.Equal(t, []string{"describe", "insert"}, sys.steps)

	sys.steps, in.Synthetic = nil, nil
	_, err = seed.New(seed.Deps{}).Prepare(context.Background(), in)
	require.NoError(t, err)
	assert.Empty(t, sys.steps)
}

// CA-DAT-03.1: models that do not load leave a warning, and the stage goes on to the test users.
func TestDAT03_ModelsThatDoNotLoadAreAWarning(t *testing.T) {
	sys := &mongooseSystem{fakeSystem: fakeSystem{framework: "express"}}
	rep, err := seed.New(seed.Deps{}).Prepare(context.Background(), seed.Input{System: sys, SrcDir: mongooseSrc(t, ""),
		Synthetic: &seed.Synthetic{Seed: 1}, Roles: []seed.Role{{Name: "user", Users: []seed.User{{Login: "a"}}}}})
	require.NoError(t, err)
	assert.Contains(t, strings.Join(rep.Warnings, "\n"), "mongoose is not installed in /app")
	assert.Len(t, rep.Users, 1)
}
