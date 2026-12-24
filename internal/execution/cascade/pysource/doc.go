// Package pysource reads the source of a Python project to learn what its author did not write in any manifest: the
// packages it imports, the version of Django that created it and the module that holds its Flask application. It only
// reads, and what it reads is data: a name that is not the one of a package never leaves it.
package pysource
