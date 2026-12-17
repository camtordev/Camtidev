// Command bunji-sim runs the simulators of one sandbox inside its network: a DNS that answers every external name
// with the proxy and a proxy that answers from the catalog (HU-SIM-01). bunji builds its image from this binary and
// starts it as the "simulators" service of the sandbox; nobody runs it by hand.
package main
