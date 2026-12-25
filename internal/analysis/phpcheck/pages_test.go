package phpcheck_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/phpcheck"
)

// HU-ANA-03: the scripts that give a whole page are the routes of a project without a framework: not the ones that
// answer a script, nor the parts of a page, nor the index, which is the folder itself.
func TestANA03_PagesOfPlainPHP(t *testing.T) {
	dir := t.TempDir()
	for name, code := range map[string]string{
		"index.php": "<html>", "order.php": "<?php session_start(); ?>\n<!DOCTYPE html>\n<html>",
		"action.php": "<?php echo '<div>1</div>';", "db.php": "<?php $db = 1;",
		"users.php":          "<?php include_once('layouts/header.php'); ?><table>",
		"layouts/header.php": "<!doctype html><body>",
		"public/help.php":    "<html>",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
		require.NoError(t, os.WriteFile(p, []byte(code), 0o600))
	}

	claims, err := phpcheck.Scan(context.Background(), dir, ".")

	require.NoError(t, err)
	var got []string
	for _, c := range claims {
		got = append(got, c.Subject+" "+c.Predicate)
		assert.NotEmpty(t, c.Evidence)
	}
	assert.ElementsMatch(t, []string{"route:GET /order.php route", "route:GET /users.php route",
		"route:GET /help.php route"}, got)
}
