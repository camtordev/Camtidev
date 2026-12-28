package sandbox

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// WrongPort is a component that listens, but not on the port that the recipe gives it: the application has its port in
// the code or in its start command and does not read PORT.
type WrongPort struct {
	Component        string
	Expected, Actual int
	// Own is set when it listens only for its own container.
	Own bool
}

// Error names the component and both ports.
func (e *WrongPort) Error() string {
	if e.Own {
		return fmt.Sprintf("component %s listens on port %d only for its own container", e.Component, e.Actual)
	}
	return fmt.Sprintf("component %s listens on port %d, not on %d", e.Component, e.Actual, e.Expected)
}

// steadyChecks is how many checks in a row must see the same other port, since a tool may open one of its own while the
// application still starts.
const steadyChecks = 8

// portWatch looks, while the system starts, for a component that listens on another port.
type portWatch struct {
	exec       func(ctx context.Context, service string, command ...string) (string, error)
	components []recipe.Component
	seen       map[string]int
	times      map[string]int
}

func newPortWatch(c *Compose, components []recipe.Component) *portWatch {
	exec := func(ctx context.Context, service string, command ...string) (string, error) {
		return c.Exec(ctx, service, nil, command...)
	}
	return &portWatch{exec: exec, components: components, seen: map[string]int{}, times: map[string]int{}}
}

// check returns a *WrongPort when a component has listened for a while on a single port that is not its own, or that
// only its own container can reach.
func (w *portWatch) check(ctx context.Context) error {
	for _, c := range w.components {
		if c.Port == 0 {
			continue
		}
		// A machine without IPv6 has no tcp6, which must not hide the ports of tcp.
		out, err := w.exec(ctx, c.Name, "sh", "-c", "cat /proc/net/tcp /proc/net/tcp6 2>/dev/null; true")
		if err != nil {
			continue // not running yet, or without a shell
		}
		ports := listeningPorts(out)
		own := len(ports) == 0
		if own {
			ports = ownPorts(out)
		}
		if len(ports) != 1 || ports[0] == c.Port && !own {
			w.times[c.Name] = 0
			continue
		}
		if w.seen[c.Name] != ports[0] {
			w.seen[c.Name], w.times[c.Name] = ports[0], 0
		}
		if w.times[c.Name]++; w.times[c.Name] >= steadyChecks {
			return &WrongPort{Component: c.Name, Expected: c.Port, Actual: ports[0], Own: own}
		}
	}
	return nil
}

// listenState is the state of a listening socket in /proc/net/tcp.
const listenState = "0A"

// listeningPorts reads the ports of /proc/net/tcp and tcp6 that other containers can reach, sorted: a socket bound to
// the loopback, such as a debugger or the DNS of Docker, is not one.
func listeningPorts(table string) []int {
	return portsOf(table, func(address string) bool { return !isLoopback(address) })
}

// ownPorts reads the ports that only the container itself can reach, without the ones of the DNS of Docker.
func ownPorts(table string) []int {
	return portsOf(table, func(address string) bool {
		return address == "0100007F" || address == "00000000000000000000000001000000"
	})
}

// portsOf reads the ports of the listening sockets whose address is one of those.
func portsOf(table string, wanted func(address string) bool) []int {
	var out []int
	for line := range strings.Lines(table) {
		f := strings.Fields(line)
		if len(f) < 4 || f[3] != listenState {
			continue
		}
		address, port, ok := strings.Cut(f[1], ":")
		n, err := strconv.ParseInt(port, 16, 32)
		if !ok || err != nil || !wanted(address) || slices.Contains(out, int(n)) {
			continue
		}
		out = append(out, int(n))
	}
	slices.Sort(out)
	return out
}

// isLoopback reads an address of /proc/net/tcp: hexadecimal, each group of four bytes in the order of the machine.
func isLoopback(address string) bool {
	raw, err := hex.DecodeString(address)
	if err != nil || (len(raw) != net.IPv4len && len(raw) != net.IPv6len) {
		return false
	}
	for i := 0; i < len(raw); i += 4 {
		slices.Reverse(raw[i : i+4])
	}
	return net.IP(raw).IsLoopback()
}
