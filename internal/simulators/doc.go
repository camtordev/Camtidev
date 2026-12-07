// Package simulators replaces everything external to the system without touching its code (HU-SIM-01, design
// RP-04): a DNS answers every external host with the proxy, the proxy terminates the connection with a certificate
// of the project's own authority and answers from a catalog of simulators, and every request is logged.
package simulators
