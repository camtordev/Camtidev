package proxy

import (
	"net/http"
	"net/http/httptest"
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

// CA-SIM-02.2: every request to the login simulator names the same host, so a token of one host of the provider is
// valid at the others, and a token in the query, as passport sends it to Google, goes in the header. The storage is
// untouched.
func TestSIM02_2_RequestsAreAdaptedToTheLoginSimulator(t *testing.T) {
	adapt := func(path, address, authorization string) *http.Request {
		in := httptest.NewRequest(http.MethodGet, address, nil)
		if authorization != "" {
			in.Header.Set("Authorization", authorization)
		}
		out := in.Clone(t.Context())
		toLogin(out, path, in)
		return out
	}

	user := adapt("/default/userinfo", "https://www.googleapis.com/oauth2/v3/userinfo?access_token=abc", "")
	assert.Equal(t, "Bearer abc", user.Header.Get("Authorization"))
	assert.Equal(t, loginIssuer, user.Host)
	kept := adapt("/default/userinfo", "https://www.googleapis.com/oauth2/v3/userinfo?access_token=abc", "Bearer own")
	assert.Equal(t, "Bearer own", kept.Header.Get("Authorization"))
	storage := adapt("/app/file.txt", "https://app.s3.amazonaws.com/file.txt?access_token=abc", "")
	assert.Equal(t, "app.s3.amazonaws.com", storage.Host)
	assert.Empty(t, storage.Header.Get("Authorization"))
}
