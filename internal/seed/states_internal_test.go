package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// CA-DAT-03.1: the words for the state of a record are the ones that the code writes, each with its owner when it is
// said there; the inputs of a page and other texts are not states.
func TestDAT03_1_StatesOfTheCode(t *testing.T) {
	states := func(name, code string) []synth.State {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
		return statesOf(dir)
	}
	assert.Equal(t, []synth.State{{Of: "BankAccount", Column: "status", Value: "ACTIVE"},
		{Of: "account", Column: "status", Value: "PENDING"}},
		states("a.py", "BankAccount.status == \"ACTIVE\"\nBankAccount.status == 'ACTIVE'\n"+
			"account.status = 'PENDING'\n"))
	assert.ElementsMatch(t, []synth.State{{Of: "order", Column: "payment_status", Value: "paid"},
		{Column: "status", Value: "open"}},
		states("a.php", "<?php if ($order->payment_status === 'paid') {} Order::where('status', 'open');"))
	assert.ElementsMatch(t, []synth.State{{Of: "Room", Column: "status", Value: "free"},
		{Of: "Room", Column: "status", Value: "busy"}},
		states("models.py", "class Room(models.Model):\n    STATUS_CHOICES = (\n        ('free', 'Free'),\n"+
			"        ('busy', 'Taken'),\n    )\n    status = models.CharField(max_length=9)\n"))
	assert.Empty(t, states("a.js", "const el = {type: 'text', name: 'x'}; res.status(200); estado.focus()"))
	assert.Empty(t, states("a.html", "<div status='x'>"))
}
