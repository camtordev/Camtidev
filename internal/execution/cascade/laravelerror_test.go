package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-02.3, CA-EJE-04.1: the dev and the repair agent read the message of the exception of Laravel, not its trace;
// any other log keeps its rule.
func TestLaravelMessage(t *testing.T) {
	const out = "\n   Illuminate\\Database\\QueryException \n\n" +
		"  SQLSTATE[HY000] [2002] Connection refused\n  DETAIL: x\n\n" +
		"  at vendor/laravel/framework/src/Connection.php:745\n    744▕ // the database's errors.\n\n" +
		"  37  artisan:35\n      Kernel::handle()\n"
	const want = "SQLSTATE[HY000] [2002] Connection refused DETAIL: x"

	assert.Equal(t, want, LaravelMessage(out))
	assert.Equal(t, want, errorLine(out))
	assert.Equal(t, "Boom", LaravelMessage("app-1  | 2026-12-24T05:48:51.2Z \napp-1  | 2026-12-24T05:48:51.2Z   Boom\n"+
		"app-1  | 2026-12-24T05:48:51.2Z \napp-1  | 2026-12-24T05:48:51.2Z   at artisan:35\n"))
	assert.Empty(t, LaravelMessage("Traceback\nValueError: no\n"))
	assert.Equal(t, "ValueError: no", errorLine("Traceback\nValueError: no\n"))
}
