// Package introspect asks the running framework for its routes (HU-ANA-02). An adapter declares the command
// and the parser of its output; a framework without one keeps the routes of the static analysis, and a failed
// command is logged and leaves those routes in place.
package introspect
