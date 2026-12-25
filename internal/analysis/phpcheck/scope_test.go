package phpcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-ANA-04.1: a field is not required when a block before it already accepts the form by another field, and it is when
// the block refuses, looks at the same field or only at the button.
func TestANA03_ChainsThatAcceptBefore(t *testing.T) {
	const check = "if (empty($_POST['b'])) { $error = 'No'; }"
	for _, code := range []string{"if ($_POST['a'] == 'guest') { save(); } else" + check,
		"if ($_POST['a'] == 'guest') { save(); } else " + check,
		"if ($_POST['a'] == 'guest') { save(); } else { " + check + " }",
		"if ($_POST['c'] == '') { die('No'); } elseif ($_POST['a'] == 'guest') { save(); } else" + check} {
		assert.NotContains(t, scan(t, "x.php", code), "b rule:required", code)
	}
	for _, code := range []string{"if (strlen($_POST['a']) < 3) { die('No'); } else" + check,
		"if (!empty($_POST['b']) && $_POST['a']) { save(); } else" + check,
		"if (isset($_POST['a'])) { show(); } else" + check, "if ($_POST['btn_back']) { back(); } else" + check} {
		assert.Contains(t, scan(t, "x.php", code), "b rule:required", code)
	}
}

// CA-ANA-04.1: the variables of a function are not the ones of the page, unless it says that it takes them.
func TestANA03_VariablesOfAFunction(t *testing.T) {
	const page, check = "$id = $_POST['id'];\n", "if (empty($id)) { die('No'); }"
	for _, code := range []string{"function find($id) { " + check + " }",
		"class A { function f($id) { " + check + " } }",
		"$f = function ($id) { " + check + " };",
		"function g() { $id = $_POST['other']; }\nfunction f($id) { " + check + " }"} {
		assert.Empty(t, scan(t, "x.php", page+code), code)
	}
	for _, code := range []string{"function f() { global $id; " + check + " }",
		"$f = function () use ($id) { " + check + " };",
		"function g() { $id = $_POST['other']; }\n" + check} {
		assert.Contains(t, scan(t, "x.php", page+code), "id rule:required", code)
	}
	assert.Contains(t, scan(t, "x.php", "function f() { $a = $_POST['a']; if (empty($a)) { die('No'); } }"),
		"a rule:required")
}
