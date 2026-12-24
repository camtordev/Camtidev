package proxy

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-SIM-02.3: the login returns to the address where the browser sees the system, not to the localhost address that
// the application has in its code. Any other address stays as it is.
func TestSIM02_3_LoginReturnsToTheAddressOfTheBrowser(t *testing.T) {
	const seen = "http://127.0.0.1:32768/"
	for _, c := range []struct{ location, referer, want string }{
		{"http://localhost:3000/callback?code=a&state=b", seen, "http://127.0.0.1:32768/callback?code=a&state=b"},
		{"http://127.0.0.1:3000/callback?code=a", seen, "http://127.0.0.1:32768/callback?code=a"},
		{"https://app.example.test/callback", seen, "https://app.example.test/callback"},
		{"http://localhost:3000/callback", "", "http://localhost:3000/callback"},
		{"http://localhost:3000/callback", "https://evil.example/", "http://localhost:3000/callback"},
		{"", seen, ""},
	} {
		resp := &http.Response{Header: http.Header{}}
		if c.location != "" {
			resp.Header.Set("Location", c.location)
		}
		returnToOrigin(resp, c.referer)
		assert.Equal(t, c.want, resp.Header.Get("Location"))
	}
}
