// Package jscheck reads the rules that the handlers of an Express application check by hand on what a form sends: a
// value that must be there, a length, an email, a pattern, a repeated password or a value that nobody else has. It
// follows a route to its handlers and a value to the functions of the project that check it. What the code leaves in
// doubt is not claimed (HU-ANA-03, HU-ANA-04).
package jscheck
