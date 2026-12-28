package cascade_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/cascade"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Logs of the machine, as Docker, npm and pip write them.
const (
	fullDisk = "#12 exporting to image\n#12 ERROR: failed to copy: write /var/lib/docker/overlay2/x/diff/app.tar: " +
		"no space left on device\n"
	npmOffline = "npm error code EAI_AGAIN\nnpm error syscall getaddrinfo\nnpm error errno EAI_AGAIN\n" +
		"npm error request to https://registry.npmjs.org/express failed, reason: getaddrinfo EAI_AGAIN " +
		"registry.npmjs.org\n"
	pipTimeout = "ERROR: Could not install packages due to an OSError: " +
		"HTTPSConnectionPool(host='files.pythonhosted.org', port=443): Read timed out.\n"
	pullLimit = "Error response from daemon: toomanyrequests: You have reached your pull rate limit. " +
		"You may increase the limit by authenticating and upgrading: https://www.docker.com/increase-rate-limit\n"
)

// E-98: a failure of the machine stops the cascade with its kind and its line: no repair, no model, no question and
// no second build.
func TestE98_MachineFailureStopsWithoutRepairs(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		build bool
		log   string
	}{
		{cascade.MachineDisk, true, fullDisk},
		{cascade.MachineNetwork, true, npmOffline},
		{cascade.MachineNetwork, true, pipTimeout},
		{cascade.MachineLimit, false, pullLimit},
	} {
		f := &sandbox.Failure{Stage: sandbox.StageStart, Component: "app", Log: tc.log, Err: sandbox.ErrUnhealthy}
		l := &executiontest.Launcher{UpErrors: []error{f}}
		if tc.build {
			f.Stage, f.Err = sandbox.StageBuild, sandbox.ErrBuild
			l = &executiontest.Launcher{BuildErrors: []error{f}}
		}
		repairer, asker := &executiontest.Repairer{}, &executiontest.Asker{}

		_, err := cascade.Cascade{Launcher: l, Repairer: repairer, MaxRepairs: 5, Asker: asker}.Run(
			context.Background(), input(project(t, nodeApp)))

		var me *cascade.MachineError
		require.ErrorAs(t, err, &me, tc.log)
		assert.Equal(t, tc.kind, me.Kind)
		assert.NotEmpty(t, me.Line)
		assert.ErrorIs(t, err, cascade.ErrMachine)
		assert.NotErrorIs(t, err, cascade.ErrNotStarted, "it is not a failure of the project")
		assert.Zero(t, repairer.Calls)
		assert.Empty(t, asker.Asked)
		assert.Len(t, l.Built, 1)
	}
}

// E-98: inside the closed sandbox the application has no network by design, and a limit of the watchers of files is
// solved by another start command: both are failures of the project, which go to the repair.
func TestE98_FailuresOfTheProjectAreRepaired(t *testing.T) {
	for _, log := range []string{
		"Error: getaddrinfo ENOTFOUND api.stripe.com\n    at GetAddrInfoReqWrap.onlookup\n",
		"Error: ENOSPC: System limit for number of file watchers reached, watch '/app/src'\n",
	} {
		l := &executiontest.Launcher{UpErrors: []error{startFailure(log)}}
		repairer := &executiontest.Repairer{}

		_, err := cascade.Cascade{Launcher: l, Repairer: repairer, MaxRepairs: 1}.Run(context.Background(),
			input(project(t, nodeApp)))

		assert.NotErrorIs(t, err, cascade.ErrMachine, log)
		assert.Equal(t, 1, repairer.Calls, log)
	}
}

// E-98: a full disk while the compose file of the project starts does not go on with Railpack, which would fail the
// same way.
func TestE98_MachineFailureOfComposeStops(t *testing.T) {
	files := map[string]string{"docker-compose.yml": "services:\n  web: {image: nginx, ports: ['80']}\n",
		"index.html": "<h1>x</h1>"}
	l := &executiontest.Launcher{UpErrors: []error{&sandbox.Failure{Stage: sandbox.StageStart, Component: "web",
		Err: errors.New("failed to register layer: write /usr/share/nginx/x: no space left on device")}}}

	res, err := cascade.Cascade{Launcher: l}.Run(context.Background(), input(project(t, files)))

	require.ErrorIs(t, err, cascade.ErrMachine)
	require.Len(t, res.Attempts, 1)
	assert.Equal(t, "compose", res.Attempts[0].Method)
}
