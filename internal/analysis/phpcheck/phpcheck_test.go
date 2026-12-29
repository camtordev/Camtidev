package phpcheck_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/phpcheck"
)

// scan returns "<field> <rule> <value>" for each rule of a page, and its links to the routes.
func scan(t *testing.T, rel, code string) []string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
	require.NoError(t, os.WriteFile(p, []byte("<?php\n"+code), 0o600))
	claims, err := phpcheck.Scan(context.Background(), dir, ".")
	require.NoError(t, err)
	var out []string
	for _, c := range claims {
		subject := strings.TrimPrefix(c.Subject, "field:"+strings.ReplaceAll(rel, ".", "_")+".")
		out = append(out, strings.TrimSpace(subject+" "+c.Predicate+" "+c.Value))
	}
	return out
}

// HU-ANA-03: what a page checks by hand is a rule of the form that it gets, said as what is wrong or as what is right
// (E-Shop-Using-PHP).
func TestANA03_ChecksOfAPage(t *testing.T) {
	got := scan(t, "signin.php", `
$email = trim($_POST['email']);
$name = mysqli_real_escape_string($db, $_POST['name'] ?? '');
if (empty($email)) { throw new Exception('Email can not be empty'); }
if (!filter_var($email, FILTER_VALIDATE_EMAIL)) { $errors[] = 'Not valid'; }
if (strlen($name) > 2 && strlen($name) < 16) { save(); } else { $error = 'Name'; }
if ($_POST['city'] == '' || strlen($_POST['zip']) != 5) { die('Bad'); }
elseif (!preg_match('/^[A-Z]+$/', $_POST['code'])) { $code_err = 'Code'; }
if ($_POST['password'] == $_POST['cpassword']) { save(); } else { $message = 'No match'; }
`)
	assert.Equal(t, []string{"email rule:required", "email rule:email", "name rule:minLength 3",
		"name rule:maxLength 15", "city rule:required", "zip rule:minLength 5", "zip rule:maxLength 5",
		"code rule:pattern ^[A-Z]+$", "cpassword rule:custom equalTo:password",
		"route:POST /signin.php route.form signin_php"}, got)
}

// HU-ANA-03: the fields that a page names in a list for its validator are required (warehouse).
func TestANA03_ListOfRequiredFields(t *testing.T) {
	assert.Equal(t, []string{"full-name rule:required", "route:POST /add.php route.form add_php"},
		scan(t, "add.php", "$req_fields = array('full-name');\nvalidate_fields($req_fields);\n"))
	assert.Empty(t, scan(t, "add.php", "$req_fields = array('full-name');\n"), "nobody checks it")
}

// CA-ANA-04.1: what the code leaves in doubt is not claimed.
func TestANA03_DoubtfulChecks(t *testing.T) {
	for name, code := range map[string]string{
		"no refusal":         "if (empty($_POST['a'])) { $a = 'none'; }",
		"both must fail":     "if (empty($_POST['a']) && empty($_POST['b'])) { die(); }",
		"one is enough":      "if (strlen($_POST['a']) > 3 || $x) { save(); } else { die(); }",
		"two forms":          "if (strlen($_POST['a']) < 3) { die(); } if (strlen($_POST['a']) < 8) { die(); }",
		"not a field":        "$a = $row['a']; if (empty($a)) { die(); }",
		"a forbidden one":    "if (preg_match('/[0-9]/', $_POST['a'])) { die(); }",
		"options":            "if (!preg_match('/^a/i', $_POST['a'])) { die(); }",
		"other fields":       "if ($_POST['from'] == $_POST['to']) { die(); }",
		"a variable of both": "$v = $_POST['a']; $v = $_POST['b']; if (empty($v)) { die(); }",
		"refused inside":     "if (empty($_POST['a'])) { if ($strict) { die(); } }",
	} {
		assert.Empty(t, scan(t, "x.php", code), name)
	}
}

// The folder of the server is not part of the address of its pages.
func TestANA03_AddressOfAPage(t *testing.T) {
	got := scan(t, "public/users/add.php", "if (empty($_POST['a'])) { die(); }")
	assert.Contains(t, got, "route:POST /users/add.php route.form users/add_php")
}

// HU-ANA-03: a pattern that a variable holds is the same rule as one written in the call, and one that takes addresses
// and nothing else asks for an email (simple-e-commerce-website-with-php-mysqli). A variable that changes says nothing.
func TestANA03_PatternInAVariable(t *testing.T) {
	got := scan(t, "register.php", `
$name = $_POST['name'];
$email = $_POST['email'];
$code = $_POST['code'];
$letters = "/^[a-zA-Z ]+$/";
$address = "/^[_a-z0-9-]+(\.[_a-z0-9-]+)*@[a-z0-9]+(\.[a-z]{2,4})$/";
$any = "/^a$/";
$any = "/^b$/";
if (!preg_match($letters, $name)) { echo "not valid"; exit(); }
if (!preg_match($address, $email)) { echo "not valid"; exit(); }
if (!preg_match($any, $code)) { echo "not valid"; exit(); }`)

	assert.Equal(t, []string{"name rule:pattern ^[a-zA-Z ]+$",
		`email rule:pattern ^[_a-z0-9-]+(\.[_a-z0-9-]+)*@[a-z0-9]+(\.[a-z]{2,4})$`, "email rule:email",
		"route:POST /register.php route.form register_php"}, got)
}
