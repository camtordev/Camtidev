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
