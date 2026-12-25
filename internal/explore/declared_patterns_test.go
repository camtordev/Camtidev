package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-01.2: a page that a declared route with a parameter serves is that route (/product/shirt of
// django-ecommerce), unless the code declares the page itself or its last word names a screen.
func TestEXP01_2_DeclaredParametersNameTheirPages(t *testing.T) {
	v := newDataValues(nil, []string{"/product/offers", "/tag/recent/x"},
		"/product/{id}", "/tag/{id}/{id}", "/tag/recent/{id}", "/{id}", "/post/{id}/edit")
	for path, want := range map[string]string{
		"/product/shirt/":  "/product/{id}",
		"/product/offers":  "/product/offers",
		"/product/new":     "/product/new",
		"/product/a/b":     "/product/a/b",
		"/tag/cats/old":    "/tag/{id}/{id}",
		"/tag/recent/cats": "/tag/recent/{id}",
		"/tag/recent/x":    "/tag/recent/x",
		"/post/hello/edit": "/post/{id}/edit",
		"/post/7/edit":     "/post/{id}/edit",
		"/about-us":        "/about-us",
	} {
		assert.Equal(t, want, v.pattern(path), path)
	}
}

// CA-EXP-01.2: an address at the root is data only when the framework listed its routes and has one for it: /casa is
// the page of a link, and /about, which is declared, is not. Without the whole list, /casa may be a page that nobody
// knows.
func TestEXP01_2_DataAtTheRoot(t *testing.T) {
	v := newDataValues(nil, []string{"/about", "/admin/links"}, "/{id}", "/{id}/edit")
	assert.Equal(t, "/casa", v.pattern("/casa"))
	v.complete = true
	for path, want := range map[string]string{"/casa": "/{id}", "/casa/edit": "/{id}/edit", "/about": "/about",
		"/": "/", "/login": "/login", "/admin/links": "/admin/links", "/casa/x": "/casa/x"} {
		assert.Equal(t, want, v.pattern(path), path)
	}
}
