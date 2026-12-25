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

// rulesOf returns "<field> <rule> <value>" for each rule of x.php in a project with other files.
func rulesOf(t *testing.T, files map[string]string) []string {
	t.Helper()
	dir := t.TempDir()
	for rel, code := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte("<?php\n"+code), 0o600))
	}
	claims, err := phpcheck.Scan(context.Background(), dir, ".")
	require.NoError(t, err)
	var out []string
	for _, c := range claims {
		if name, ok := strings.CutPrefix(c.Subject, "field:x_php."); ok {
			out = append(out, strings.TrimSpace(name+" "+strings.TrimPrefix(c.Predicate, "rule:")+" "+c.Value))
			assert.NotEmpty(t, c.Evidence[0].Excerpt)
		}
	}
	return out
}

const refuse = " { header('Location: x.php?error=1'); exit(); }"

// HU-ANA-03: a function that gets a field says its rules, when it refuses the form or the page does for its answer.
func TestANA03_FunctionsThatCheckAField(t *testing.T) {
	for name, c := range map[string]struct {
		code string
		want []string
	}{
		"it stops": {"function need($v) { if (empty($v)) { die('No'); } }\nneed($_POST['a']);", []string{"a required"}},
		"error of the page": {"function need($v) { global $errors; if (strlen($v) < 3) { $errors[] = 'No'; } }\n" +
			"$a = trim($_POST['a']);\nneed($a);", []string{"a minLength 3"}},
		"error by reference": {"function need($v, &$errors) { if (empty($v)) { $errors[] = 'No'; } }\n" +
			"need($_POST['a'], $errors);", []string{"a required"}},
		"yes or no": {"function ok($v) { if (empty($v)) { return false; } return strlen($v) < 9; }\n" +
			"if (!ok($_POST['a']))" + refuse, []string{"a required", "a maxLength 8"}},
		"yes or no, at once": {"function blank($v) { return empty(trim($v)); }\n" +
			"if (blank($_POST['a']) || blank($_POST['b']))" + refuse, []string{"a required", "b required"}},
		"a result": {"function bad($n, $e) { $result; if (empty($n) || empty($e)) { $result = true; } else { " +
			"$result = false; } return $result; }\nif (bad($_POST['a'], $_POST['b']) !== false)" + refuse,
			[]string{"a required", "b required"}},
		"two fields": {"function same($p, $r) { if ($p !== $r) { return false; } return true; }\n" +
			"if (same($_POST['pwd'], $_POST['pwdRepeat']) === false)" + refuse,
			[]string{"pwdRepeat custom equalTo:pwd"}},
		"changed inside": {"function ok($v) { $v = trim($v); return $v != ''; }\nif (!ok($_POST['a']))" + refuse,
			[]string{"a required"}},
	} {
		assert.Equal(t, c.want, rulesOf(t, map[string]string{"x.php": c.code}), name)
	}
}

// CA-ANA-04.1: a function whose refusal nobody sees, or that the page does not have for sure, says nothing.
func TestANA03_FunctionsInDoubt(t *testing.T) {
	const need = "function need($v) { if (empty($v)) { die('No'); } }\n"
	for name, files := range map[string]map[string]string{
		"its own error": {"x.php": "function need($v) { if (empty($v)) { $error = 'No'; } }\nneed($_POST['a']);"},
		"nobody looks":  {"x.php": "function ok($v) { return !empty($v); }\nok($_POST['a']);"},
		"another way":   {"x.php": "function has($v) { return empty($v); }\nif (!has($_POST['a'])) { die('No'); }"},
		"several ways": {"x.php": "function ok($v, $k) { if ($k) { return true; } if (empty($v)) { return false; } " +
			"return true; }\nif (!ok($_POST['a'], $k)) { die('No'); }"},
		"not included": {"x.php": "need($_POST['a']);", "lib.php": need},
		"two of a name": {"x.php": "include 'a.php';\ninclude 'b.php';\nneed($_POST['a']);", "a.php": need,
			"b.php": need},
		"two levels":       {"x.php": need + "function all($v) { need($v); }\nall($_POST['a']);"},
		"not a field":      {"x.php": need + "need($row['a']);"},
		"with another one": {"x.php": need + "if (!empty($_POST['b'])) { need($_POST['a']); }"},
	} {
		assert.Empty(t, rulesOf(t, files), name)
	}
}

// HU-ANA-03: the functions come from the files that the page includes, also through another one.
func TestANA03_FunctionsOfIncludedFiles(t *testing.T) {
	const need = "function need($v) { if (empty($v)) { die('No'); } }\n"
	for name, files := range map[string]map[string]string{
		"literal":  {"x.php": "require_once 'inc/lib.php';\nneed($_POST['a']);", "inc/lib.php": need},
		"with dir": {"x.php": "require(__DIR__ . '/inc/lib.php');\nneed($_POST['a']);", "inc/lib.php": need},
		"through another": {"x.php": "include 'inc/all.php';\nneed($_POST['a']);", "inc/all.php": "include 'lib.php';",
			"inc/lib.php": need, "old/lib.php": need},
	} {
		assert.Equal(t, []string{"a required"}, rulesOf(t, files), name)
	}
}
