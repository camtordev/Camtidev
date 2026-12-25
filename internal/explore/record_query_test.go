package explore

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EXP-01: the pages of PHP show a record with "?id=5" and end the session at logout.php (warehouse).
func TestEXP01_LinksOfPagesWithExtension(t *testing.T) {
	base, err := url.Parse("http://127.0.0.1:8080/home.php")
	require.NoError(t, err)
	for href, want := range map[string]string{
		"edit_user.php?id=5":             "/edit_user.php?id=5",
		"edit.php?action=edit&userId=5":  "/edit.php?action=edit&userId=5",
		"product.php?page=2":             "/product.php",
		"product.php?id=":                "/product.php",
		"index.php?lang=fr":              "/index.php",
		"delete_product.php?id=5":        "/delete_product.php",
		"product.php?action=delete&id=5": "/product.php",
		"video.php?width=5":              "/video.php",
		"/sales/12?page=2":               "/sales/12",
		"#/blog/5":                       "/home.php#/blog/5",
		"/#!/users?q=a":                  "/#!/users",
		"x.php?id=5#/tab":                "/x.php?id=5#/tab",
		"/#top":                          "/",
		"/#/":                            "/",
	} {
		got, ok := linkTarget(base, href)
		require.True(t, ok, href)
		assert.Equal(t, want, got.sample(), href)
		assert.NotContains(t, got.pattern, "?", href)
	}
	for _, href := range []string{"logout.php", "logout.php?id=3", "/admin/sign-out.jsp", "/logout"} {
		_, ok := linkTarget(base, href)
		assert.False(t, ok, href)
	}
	assert.True(t, endsSession.MatchString("/logout.php"))
	assert.False(t, endsSession.MatchString("/logout.php/done"))
}
