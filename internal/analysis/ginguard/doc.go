// Package ginguard reads from the source of a Gin application which of its routes sit behind a middleware that asks for
// a session or a permission. Gin keeps the middleware of a route as a list of functions built while the program starts:
// a group copies the one of its parent, Use adds to it for the routes registered later, and groups travel as arguments
// between functions and packages. So the package follows the start of the program from main, in the order of its
// statements, without running it: values it cannot know stay unknown and what depends on them is not claimed
// (HU-ANA-02, HU-ANA-04).
package ginguard
