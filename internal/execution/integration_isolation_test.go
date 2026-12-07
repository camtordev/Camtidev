//go:build integration

package execution_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/executiontest"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// isolatedEngine is the engine with the network closed and the containers limited to 512 MB.
func isolatedEngine() *execution.Engine {
	return execution.New(execution.Deps{Patcher: executiontest.SessionPatcher(),
		Isolation: &sandbox.Isolation{Limits: sandbox.Limits{MemoryMB: 512, CPUs: 1, PIDs: 256}}})
}

const dialExternal = `const s=require('net').connect({host:'1.1.1.1',port:80});` +
	`s.setTimeout(4000,()=>{console.log('BLOCKED');process.exit(0)});` +
	`s.on('connect',()=>{console.log('OPEN');process.exit(0)});` +
	`s.on('error',()=>{console.log('BLOCKED');process.exit(0)})`

// T-EJE-09.1: from the application container, a direct connection to an external address is blocked; the system
// still answers through its entry point.
func TestEJE09_1_DirectConnectionToAnExternalAddressIsBlocked(t *testing.T) {
	_, sys := run(t, isolatedEngine(), project(t, executiontest.Fixture(t, "f-inc"), "eje0901inc"))
	t.Cleanup(func() { _ = isolatedEngine().Stop(ctx(t), sys) })

	out, err := sys.Exec(ctx(t), "app", nil, "node", "-e", dialExternal)

	require.NoError(t, err)
	assert.Contains(t, out, "BLOCKED")
	status, _ := get(t, sys.URL+"/")
	assert.Equal(t, 200, status)
}

// T-EJE-09.2: a process that eats memory is killed at the limit; the host and the system are not affected.
func TestEJE09_2_MemoryHogIsStoppedAtTheLimit(t *testing.T) {
	_, sys := run(t, isolatedEngine(), project(t, executiontest.Fixture(t, "f-inc"), "eje0902inc"))
	t.Cleanup(func() { _ = isolatedEngine().Stop(ctx(t), sys) })

	_, err := sys.Exec(ctx(t), "app", nil, "node", "-e",
		"const a=[];for(;;)a.push(Buffer.alloc(64*1024*1024,1))")

	require.Error(t, err, "the process is killed when it passes 512 MB")
	status, _ := get(t, sys.URL+"/")
	assert.Equal(t, 200, status)
}

// T-EJE-09.3: after the run there are no containers, networks or volumes of it, and the sweep cleans what a dead run
// left.
func TestEJE09_3_NothingIsLeftAfterTheRun(t *testing.T) {
	eng := isolatedEngine()
	p := project(t, executiontest.Fixture(t, "f-inc"), "eje0903inc")
	_, sys := run(t, eng, p)
	require.NoError(t, eng.Stop(ctx(t), sys))
	label := "label=" + sandbox.RunLabel + "=" + execution.ProjectName("eje0903inc")
	for _, args := range [][]string{{"ps", "-aq"}, {"network", "ls", "-q"}, {"volume", "ls", "-q"}} {
		out, err := exec.Command("docker", append(args, "--filter", label)...).Output()
		require.NoError(t, err)
		assert.Empty(t, strings.TrimSpace(string(out)), strings.Join(args, " "))
	}
}
