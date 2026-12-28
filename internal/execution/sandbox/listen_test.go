package sandbox

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// procNet has a server on 0.0.0.0:8000 and [::]:8000, a debugger on 127.0.0.1:9229, the DNS of Docker and an open
// connection.
const procNet = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:1F40 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 1 1 0 100 0 0 10 0
   1: 0100007F:240D 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 2 1 0 100 0 0 10 0
   2: 0B00007F:9C41 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 3 1 0 100 0 0 10 0
   3: 0202A8C0:B5F2 0302A8C0:1538 01 00000000:00000000 00:00000000 00000000     0        0 4 1 0 100 0 0 10 0
   0: 00000000000000000000000000000000:1F40 00000000000000000000000000000000:0000 0A 00000000:00000000 00:0 0 0 0 5
   1: 00000000000000000000000001000000:0BB8 00000000000000000000000000000000:0000 0A 00000000:00000000 00:0 0 0 0 6
`

func TestListeningPorts(t *testing.T) {
	assert.Equal(t, []int{8000}, listeningPorts(procNet))
	assert.Empty(t, listeningPorts("cat: no such file\n"))
}

// CA-EJE-06.2: a component that listens for a while on a single port that is not its own is reported at once, with both
// ports; one that listens on its own, or that still starts, is not.
func TestEJE06_2_ComponentOnAnotherPort(t *testing.T) {
	running := false
	w := &portWatch{seen: map[string]int{}, times: map[string]int{},
		components: []recipe.Component{{Name: "app", Port: 5000}, {Name: "ok", Port: 8000}},
		exec: func(context.Context, string, ...string) (string, error) {
			if !running {
				return "", errors.New("not running")
			}
			return procNet, nil
		}}
	require.NoError(t, w.check(context.Background()))
	running = true
	for range steadyChecks - 1 {
		require.NoError(t, w.check(context.Background()))
	}

	err := w.check(context.Background())

	var wrong *WrongPort
	require.ErrorAs(t, err, &wrong)
	assert.Equal(t, WrongPort{Component: "app", Expected: 5000, Actual: 8000}, *wrong)
}

// CA-EJE-06.2: a component that listens only for its own container is reported too, whatever its port is; its debugger
// is not one while it listens for the others.
func TestEJE06_2_ComponentThatListensForItself(t *testing.T) {
	const own = "   1: 0100007F:1388 00000000:0000 0A 0:0 0:0 0 0 0 1\n" +
		"   2: 0B00007F:9C41 00000000:0000 0A 0:0 0:0 0 0 0 1\n"
	w := &portWatch{seen: map[string]int{}, times: map[string]int{},
		components: []recipe.Component{{Name: "app", Port: 5000}},
		exec:       func(context.Context, string, ...string) (string, error) { return own, nil }}
	for range steadyChecks - 1 {
		require.NoError(t, w.check(context.Background()))
	}
	var wrong *WrongPort
	require.ErrorAs(t, w.check(context.Background()), &wrong)
	assert.Equal(t, WrongPort{Component: "app", Expected: 5000, Actual: 5000, Own: true}, *wrong)
}
