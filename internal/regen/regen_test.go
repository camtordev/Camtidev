package regen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/regen"
)

// Screens of the F-LAR model.
const (
	scrCustomers = "scr_51968946e86e" // GET /customers
	scrCreate    = "scr_57e0820d9932" // GET /customers/create
	scrLogin     = "scr_86fc65c6f45d" // GET /login
	scrUsers     = "scr_b408bb422fff" // GET /users
	scrCustomer  = "scr_b84a013b9a3f" // GET /customers/{customer}
	scrDashboard = "scr_d3dd5cc0730a" // GET /dashboard
)

func flar(t *testing.T) *model.Model {
	t.Helper()
	data, err := os.ReadFile("../../testdata/fixtures/f-lar/model.json")
	require.NoError(t, err)
	m, err := model.Decode(data)
	require.NoError(t, err)
	return m
}

// T-REG-02.1: changing the view of customers affects only the screens of customers (CA-REG-02.1).
func TestREG02_1_CustomerViewAffectsOnlyCustomerScreens(t *testing.T) {
	p := regen.Affect([]string{"resources/views/customers/create.blade.php"}, flar(t))
	require.False(t, p.Full, p.Reason)
	assert.Equal(t, []string{scrCustomers, scrCreate, scrCustomer}, p.Affected)
	assert.Equal(t, []string{"/customers", "/customers/create", "/customers/{customer}"}, p.Routes)
	assert.NotContains(t, p.Affected, scrDashboard)
	assert.NotContains(t, p.Affected, scrUsers)
}

// The rules of a form request belong to the fields of their screen.
func TestREG02_1_RequestRulesAffectTheirScreen(t *testing.T) {
	p := regen.Affect([]string{"app/Http/Requests/StoreCustomerRequest.php"}, flar(t))
	require.False(t, p.Full)
	assert.Contains(t, p.Affected, scrCreate)
	assert.NotContains(t, p.Affected, scrLogin)
}

// CA-REG-02.3: dependencies, migrations and global configuration reprocess everything.
func TestREG02_3_GlobalChangeIsFull(t *testing.T) {
	for _, f := range []string{"database/migrations/2027_01_01_000000_add_phone.php", "composer.lock",
		"package.json", ".env.example", "config/app.php", ".bunji/config.yml", "db/migrate/001_x.rb",
		"vite.config.ts", "src/main/resources/application.properties"} {
		p := regen.Affect([]string{"resources/views/customers/create.blade.php", f}, flar(t))
		assert.True(t, p.Full, f)
		assert.Equal(t, regen.ReasonGlobal, p.Reason, f)
		assert.Equal(t, f, p.File)
	}
}

// CA-REG-02.4: a change no evidence ties to a screen reprocesses everything, by caution.
func TestREG02_4_UnmappedChangeIsFull(t *testing.T) {
	p := regen.Affect([]string{"app/Support/helpers.php"}, flar(t))
	assert.True(t, p.Full)
	assert.Equal(t, regen.ReasonUnmapped, p.Reason)
	assert.Equal(t, "app/Support/helpers.php", p.File)
}

// The review decisions are reapplied on every run; changing them reprocesses nothing.
func TestREG02_ReviewDecisionsAreNotAChange(t *testing.T) {
	p := regen.Affect([]string{".bunji/review.yml"}, flar(t))
	assert.False(t, p.Full)
	assert.Empty(t, p.Affected)
}

// CA-REG-02.2: the entities of the screens not explored again come from the previous model, with their IDs.
func TestREG02_2_MergeKeepsTheOtherScreens(t *testing.T) {
	prev := flar(t)
	p := regen.Affect([]string{"resources/views/customers/create.blade.php"}, prev)
	next := withoutScreens(prev, func(id string) bool { return !slices.Contains(p.Affected, id) })

	merged, reused := regen.Merge(prev, next, p.Affected)

	assert.ElementsMatch(t, []string{scrLogin, scrUsers, scrDashboard}, reused.Screens)
	require.NoError(t, model.CheckIntegrity(merged))
	before, err := model.Encode(prev)
	require.NoError(t, err)
	after, err := model.Encode(merged)
	require.NoError(t, err)
	assert.JSONEq(t, string(before), string(after), "nothing changed: the merge rebuilds the same model")
}

// An entity explored again stays as the new run found it.
func TestREG02_2_MergePrefersTheNewEntities(t *testing.T) {
	prev := flar(t)
	next := withoutScreens(prev, func(id string) bool { return id != scrCreate })
	i := slices.IndexFunc(next.Screens, func(s model.Screen) bool { return s.ID == scrCreate })
	next.Screens[i].Title = "Cliente nuevo"

	merged, _ := regen.Merge(prev, next, []string{scrCreate})

	j := slices.IndexFunc(merged.Screens, func(s model.Screen) bool { return s.ID == scrCreate })
	assert.Equal(t, "Cliente nuevo", merged.Screens[j].Title)
	assert.Len(t, merged.Screens, len(prev.Screens))
	assert.Len(t, merged.Transitions, len(prev.Transitions), "links from the screen explored again are kept")
	require.NoError(t, model.CheckIntegrity(merged))
}

// withoutScreens returns a copy of m without the entities of the screens drop reports.
func withoutScreens(m *model.Model, drop func(string) bool) *model.Model {
	data, _ := model.Encode(m)
	out, _ := model.Decode(data)
	states := map[string]bool{}
	out.Screens = slices.DeleteFunc(out.Screens, func(s model.Screen) bool { return drop(s.ID) })
	out.States = slices.DeleteFunc(out.States, func(s model.State) bool {
		states[s.ID] = drop(s.Screen)
		return drop(s.Screen)
	})
	elements := map[string]bool{}
	out.Elements = slices.DeleteFunc(out.Elements, func(e model.Element) bool {
		elements[e.ID] = states[e.State]
		return states[e.State]
	})
	fields := map[string]bool{}
	out.Fields = slices.DeleteFunc(out.Fields, func(f model.Field) bool {
		fields[f.ID] = drop(f.Screen)
		return drop(f.Screen)
	})
	rules := map[string]bool{}
	out.Rules = slices.DeleteFunc(out.Rules, func(r model.Rule) bool {
		rules[r.ID] = fields[r.Field]
		return fields[r.Field]
	})
	actions := map[string]bool{}
	out.Actions = slices.DeleteFunc(out.Actions, func(a model.Action) bool {
		actions[a.ID] = elements[a.Element]
		return elements[a.Element]
	})
	out.Transitions = slices.DeleteFunc(out.Transitions, func(t model.Transition) bool {
		return states[t.From] || states[t.To] || actions[t.Action]
	})
	gone := func(id string) bool {
		return (strings.HasPrefix(id, model.PrefixScreen) && drop(id)) || states[id] || elements[id] || fields[id] ||
			rules[id] || actions[id]
	}
	used := map[string]bool{}
	out.Facts = slices.DeleteFunc(out.Facts, func(f model.Fact) bool {
		if gone(f.Subject) {
			return true
		}
		for _, e := range f.Evidence {
			used[e] = true
		}
		return false
	})
	for _, s := range out.States {
		used[s.Screenshot] = true
	}
	out.Evidence = slices.DeleteFunc(out.Evidence, func(e model.Evidence) bool { return !used[e.ID] })
	out.Flows = nil
	out.Discrepancies = nil
	return out
}

func TestREG02_IndexKeepsTheAnalysesOfEachRepository(t *testing.T) {
	cache := t.TempDir()
	idx, err := regen.OpenIndex(func() (string, error) { return cache, nil })
	require.NoError(t, err)

	_, ok, err := idx.Previous("github.com/a/b", "k2")
	require.NoError(t, err)
	assert.False(t, ok, "no analysis yet")

	require.NoError(t, idx.Record("github.com/a/b", regen.Entry{SHA: "s1", Key: "k1"}))
	require.NoError(t, idx.Record("github.com/a/b", regen.Entry{SHA: "s2", Key: "k2"}))
	require.NoError(t, idx.Record("github.com/x/y", regen.Entry{SHA: "s9", Key: "k9"}))

	e, ok, err := idx.Previous("github.com/a/b", "k3")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, regen.Entry{SHA: "s2", Key: "k2"}, e)

	e, _, err = idx.Previous("github.com/a/b", "k2")
	require.NoError(t, err)
	assert.Equal(t, "k1", e.Key, "the current key is not its own previous analysis")
	assert.FileExists(t, filepath.Join(cache, "bunji", regen.IndexFileName))
}

func TestREG02_ChangedFilesFromGit(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.email=t@example.com",
			"-c", "user.name=t"}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return string(out)
	}
	write := func(name, body string) {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600))
	}
	run("init", "-q")
	write("a.txt", "1")
	write("views/old.blade.php", "x")
	run("add", ".")
	run("commit", "-q", "-m", "one")
	first := run("rev-parse", "HEAD")[:40]
	write("a.txt", "2")
	run("mv", "views/old.blade.php", "views/new.blade.php")
	run("commit", "-q", "-am", "two")
	second := run("rev-parse", "HEAD")[:40]

	files, err := regen.Changed(t.Context(), dir, first, second)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "views/new.blade.php", "views/old.blade.php"}, files)

	write("b.txt", "untracked")
	files, err = regen.Changed(t.Context(), dir, second, "")
	require.NoError(t, err)
	assert.Equal(t, []string{"b.txt"}, files)

	_, err = regen.Changed(t.Context(), dir, "0000000000000000000000000000000000000000", "")
	assert.Error(t, err)
}

func TestREG02_PlanFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), regen.PlanFileName)
	p := regen.Affect([]string{"resources/views/customers/create.blade.php"}, flar(t))
	require.NoError(t, regen.WritePlan(file, p))
	got, err := regen.ReadPlan(file)
	require.NoError(t, err)
	assert.Equal(t, p, got)
	assert.True(t, got.Partial())
	assert.True(t, regen.FullPlan(regen.ReasonNoPrevious).Full)
}
