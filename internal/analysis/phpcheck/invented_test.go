package phpcheck_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-ANA-04.1: a block that clears the error, that does the work of the page and leaves, or that names a variable which
// only looks like an error refuses nothing.
func TestANA03_BlocksThatAccept(t *testing.T) {
	const save = "mysqli_query($db, $sql); header('Location: list.php'); exit;"
	for name, code := range map[string]string{
		"clears the error":  "if (strlen($_POST['a']) > 3) { $error = ''; }",
		"no error":          "if (strlen($_POST['a']) > 3) { $has_error = false; $errors = []; }",
		"saves and leaves":  "if (strlen($_POST['a']) > 3) { " + save + " }",
		"keeps the old one": "if (empty($_POST['password'])) { " + save + " }",
		"not an error":      "if (empty($_POST['a'])) { $referrer = 'none'; $preferred = 1; $override = 1; }",
		"a request":         "$request = array('a'); validate($request);",
		"only with another": "if (!empty($_POST['new_pass'])) { if (empty($_POST['old_pass'])) { die('Old?'); } }",
	} {
		assert.Empty(t, scan(t, "x.php", code), name)
	}
	assert.Equal(t, []string{"a rule:minLength 4", "route:POST /x.php route.form x_php"},
		scan(t, "x.php", "if (strlen($_POST['a']) > 3) { "+save+" } else { $error = 'Short'; }"))
}

// HU-ANA-03: the usual ways to refuse a form keep their rules, whatever the syntax.
func TestANA03_BlocksThatRefuse(t *testing.T) {
	const link = "route:POST /x.php route.form x_php"
	for code, want := range map[string]string{
		"if (empty($_POST['a'])): $nameErr = 'No'; endif;":                                  "a rule:required",
		"if (empty($_POST['a'])) die('No');":                                                "a rule:required",
		"if (empty($_POST['a'])) { header('Location: x.php?error=empty'); exit(); }":        "a rule:required",
		"if (isset($_POST['send'])) { if (empty($_POST['a'])) { $msg_err = 'No'; } }":       "a rule:required",
		"if (!empty($_POST['submit'])) { if (empty($_POST['a'])) { die('No'); } }":          "a rule:required",
		`if (!preg_match('/^\\d+$/', $_POST['a'])) { die('No'); }`:                          `a rule:pattern ^\d+$`,
		"if (strlen($_POST['a']) < 3) { echo 'Short'; exit; } else { mysqli_query($db); }":  "a rule:minLength 3",
		"if ($x) { save(); } else if (strlen($_POST['a']) >= 9) { $errors['a'] = 'Long'; }": "a rule:maxLength 8",
	} {
		assert.Equal(t, []string{want, link}, scan(t, "x.php", code), code)
	}
}
