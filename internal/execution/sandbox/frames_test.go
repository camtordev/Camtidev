package sandbox

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EJE-06.3: the log of a failed start keeps what failed and the first frames of each trace, in PHP, Java and Node.
func TestEJE06_3_ShortTraces(t *testing.T) {
	const p = "app-1  | 2026-12-24T10:12:44.1Z "
	for _, frame := range []string{"#%d /app/vendor/laravel/Migrator.php(77): run()",
		"\tat org.flywaydb.core.Run.go(Run.java:%d)",
		"    at Object.load (/app/server.js:%d:3)"} {
		log := p + "2099_01_01_000000_broken .... 0.2ms FAIL\n"
		for i := range 40 {
			log += p + fmt.Sprintf(frame, i+10) + "\n"
		}
		log += p + "Caused by: no table\n"

		got := shortTraces(log)

		assert.Contains(t, got, "FAIL\n", frame)
		assert.Contains(t, got, "Caused by: no table", frame)
		assert.Equal(t, 5, strings.Count(got, "\n"), frame)
	}
	const plain = "look at line 3\nstarted (pid 4)\n"
	assert.Equal(t, plain, shortTraces(plain))
}
