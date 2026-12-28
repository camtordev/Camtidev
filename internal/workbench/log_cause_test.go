package workbench_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/workbench"
)

// HU-CLI-03 (encargo final, tarea 11): the cause that goes first to the model is not a warning or a missing library
// of a graphics card.
func TestCLI03_CauseIsNotAWarning(t *testing.T) {
	log := "W tensorflow/stream_executor/cuda: could not load dynamic library 'libcudnn.so.8'; error: not found\n" +
		"npm WARN deprecated inflight@1.0.6\nError: Cannot find module 'express'\n    at Module._resolveFilename\n"
	assert.Equal(t, "Error: Cannot find module 'express'", workbench.Cause(log))
}
