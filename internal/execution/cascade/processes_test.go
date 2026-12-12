package cascade_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/recipe"
)

func fLar() string { return filepath.Join("..", "..", "..", "testdata", "fixtures", "f-lar") }

// F-LAR: a database queue gets a worker and its scheduled task gets the scheduler (CA-EJE-07.1, 07.2).
func TestEJE07_LaravelQueueAndScheduler(t *testing.T) {
	in := input(fLar())
	in.Target.WorkDir = t.TempDir()
	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), in)
	require.NoError(t, err)

	require.Len(t, res.Recipe.Processes, 1)
	assert.Equal(t, recipe.Process{Name: "proc-queue", Component: "app", Command: "php artisan queue:work",
		Source: recipe.SourceAdapter}, res.Recipe.Processes[0])
	require.NotNil(t, res.Recipe.Scheduler)
	assert.Equal(t, recipe.Scheduler{Component: "app", Command: "php artisan schedule:run"}, *res.Recipe.Scheduler)
}

// The Procfile gives a process for every line except web and release.
func TestEJE07_ProcfileProcesses(t *testing.T) {
	files := map[string]string{"package.json": `{"name":"x","scripts":{"start":"node server.js"}}`,
		"server.js": "x",
		"Procfile": "web: node server.js\nrelease: node migrate.js\nWorker: node jobs.js --fast\n" +
			"mailer: node mail.js\n"}
	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), input(project(t, files)))
	require.NoError(t, err)
	var got []string
	for _, p := range res.Recipe.Processes {
		got = append(got, p.Name+"="+p.Command+"/"+p.Source)
	}
	assert.Equal(t, []string{"proc-worker=node jobs.js --fast/procfile", "proc-mailer=node mail.js/procfile"}, got)
	assert.Nil(t, res.Recipe.Scheduler)
}

// T-EJE-07.3: a worker with a non-standard name is reported for the dev to declare, and not started.
func TestEJE07_3_UnknownWorkerIsReported(t *testing.T) {
	files := map[string]string{
		"package.json": `{"name":"x","scripts":{"start":"node server.js","emails-consumer":"node consume.js"}}`,
		"server.js":    "x"}
	res, err := cascade.Cascade{Launcher: &executiontest.Launcher{}}.Run(context.Background(), input(project(t, files)))
	require.NoError(t, err)

	assert.Empty(t, res.Recipe.Processes)
	require.Len(t, res.Undeclared, 1)
	assert.Equal(t, "undeclared_process", res.Undeclared[0].Type)
	assert.Equal(t, "app", res.Undeclared[0].Component)
	assert.Contains(t, res.Undeclared[0].Hint, "emails-consumer")
	assert.Contains(t, res.Undeclared[0].Hint, "processes:")
}
