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

// CA-DAT-03.1: the enum that the code declares as the type of a field says all its values, in each language, and its
// other texts are not values (inventory-management-system).
func TestDAT03_1_EnumsOfTheCode(t *testing.T) {
	want := []synth.State{{Of: "Order", Column: "pay", Value: "cash", Declared: true},
		{Of: "Order", Column: "pay", Value: "bank", Declared: true}}
	upper := []synth.State{{Of: "Order", Column: "pay", Value: "CASH", Declared: true},
		{Of: "Order", Column: "pay", Value: "BANK", Declared: true}}
	for _, c := range []struct {
		name  string
		want  []synth.State
		files map[string]string
	}{
		{"php", want, map[string]string{
			"Pay.php": "<?php enum Pay: string {\n case CASH = 'cash';\n case BANK = 'bank';\n" +
				" public function label(): string { return match($this) { self::CASH => 'Money' }; } }",
			"Order.php": "<?php\nclass Order extends Model {\n protected $casts = ['pay' => \\App\\Enums\\Pay::class," +
				" 'user' => User::class];\n}"}},
		{"typescript", want, map[string]string{
			"a.ts": "export enum Pay {\n  Cash = 'cash',\n  Bank = 'bank',\n}\n" +
				"export class Order {\n  @Column()\n  pay: Pay;\n  name: string;\n}\n"}},
		{"java", upper, map[string]string{
			"Pay.java": "public enum Pay {\n  CASH(\"Cash, COINS\"), BANK(\"Bank\");\n  private String label;\n}",
			"Order.java": "public class Order {\n  @Enumerated(EnumType.STRING)\n  private Pay pay;\n" +
				"  private String name;\n}"}},
		{"python", want, map[string]string{
			"models.py": "class Order(models.Model):\n    class Pay(models.TextChoices):\n" +
				"        CASH = 'cash', 'Cash'\n" +
				"        BANK = 'bank', 'Bank'\n\n    note = 'other'\n" +
				"    pay = models.CharField(max_length=9, choices=Pay.choices)\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, code := range c.files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(code), 0o600))
			}
			assert.ElementsMatch(t, c.want, statesOf(dir))
		})
	}
}
