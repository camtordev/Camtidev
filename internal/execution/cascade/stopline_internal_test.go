package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// HU-CLI-03 (encargo final, tarea 11): the reason of a question is the line that stopped the process, not the last
// warning that looks like an error (WorkHub-AI).
func TestCLI03_LineThatStoppedTheProcess(t *testing.T) {
	const log = "Traceback (most recent call last):\n  File \"/app/app.py\", line 3, in <module>\n" +
		"ModuleNotFoundError: No module named 'flask_cors'\n" +
		"W0000 00:00:1700000000.1 cuda_executor.cc:1015] could not load dynamic library 'libcudart.so.12'; " +
		"dlerror: not found\nWARNING: Retrying (Retry(total=4)) after connection broken: /simple/x/\n"
	assert.Equal(t, "ModuleNotFoundError: No module named 'flask_cors'", errorLine(log))
	assert.Equal(t, "WARNING: only a warning", errorLine("WARNING: only a warning\n"), "with nothing else, it is it")
}
