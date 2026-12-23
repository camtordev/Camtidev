package explore

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The profile of a test user is the route of every profile: /user/demo is /user/{id} (albumy, microblog, flasky).
func TestEXP01_TestUserNamesAreDataSegments(t *testing.T) {
	v := newDataValues([]Role{{Name: "user", Login: "demo@example.com"}, {Name: "staff", Login: "ana"}},
		[]string{"/user/settings", "/clientes/nuevo"})
	for path, want := range map[string]string{
		"/user/demo":               "/user/{id}",
		"/user/demo/followers":     "/user/{id}/followers",
		"/user/ana":                "/user/{id}",
		"/user/demo%40example.com": "/user/{id}",
		"/user/settings":           "/user/settings",
		"/clientes/nuevo":          "/clientes/nuevo",
		"/demo/profile":            "/demo/profile",
		"/clientes/7":              "/clientes/{id}",
	} {
		assert.Equal(t, want, v.pattern(path), path)
	}
}

// A value that a declared route has as a literal is never data, and the first segment never is: a user called
// admin does not turn /admin/usuarios or /panel/admin into data when the code declares them.
func TestEXP01_DataSegmentsNeverHideARoute(t *testing.T) {
	v := newDataValues([]Role{{Name: "admin", Login: "admin@f-demo.test"}}, []string{"/panel/admin"})
	assert.Equal(t, "/admin/usuarios", v.pattern("/admin/usuarios"))
	assert.Equal(t, "/panel/admin", v.pattern("/panel/admin"))
	assert.Equal(t, "/x", newDataValues(nil, nil).pattern("/x"), "no roles, no change")
	base, _ := url.Parse("http://app.test")
	tg, ok := newDataValues([]Role{{Login: "ana"}}, nil).linkTarget(base, "/user/ana?tab=1")
	assert.True(t, ok)
	assert.Equal(t, "/user/{id}", tg.pattern)
	assert.Equal(t, "/user/ana", tg.path, "the visited path keeps the real value")
}
