package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// D-17: which hosts are the public Internet. The services of the sandbox (by name or private IP) are not.
func TestEXP05_ExternalHosts(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://cdn.jsdelivr.net/npm/bootstrap.css": true, "https://fonts.googleapis.com/css": true,
		"http://8.8.8.8/x": true, "http://api:8000/users": false, "http://app:5000/static/app.js": false,
		"http://10.77.40.4:5000/x": false, "http://172.18.0.3/x": false, "http://127.0.0.1:3000/": false,
		"http://localhost:3000/": false, "http://demo.test/x": false,
		"https://norte.example.test/x.png": true, "http://db.internal/x": false, "not a url": false,
	} {
		assert.Equal(t, want, isExternal(raw), raw)
	}
}

// CA-EXP-05.1 with D-17: on the microblog page, the CDN failures and the JavaScript error they cause are not
// problems of the system; the hosts are listed apart.
func TestEXP05_1_InternetAssetsAreNotErrorsOfTheSystem(t *testing.T) {
	p := Page{URL: "http://10.77.40.4:5000/index", Status: 200,
		Exceptions: []string{"ReferenceError: moment is not defined"},
		Requests: []Request{
			{Method: "GET", URL: "http://10.77.40.4:5000/index", Type: "Document", Status: 200},
			{Method: "GET", URL: "https://cdn.jsdelivr.net/npm/bootstrap.min.css", Type: "Stylesheet", Failed: true},
			{Method: "GET", URL: "https://cdnjs.cloudflare.com/ajax/libs/moment.js/2.29.4/moment.min.js",
				Type: "Script", Failed: true},
		}}
	assert.Empty(t, p.problems())
	assert.Equal(t, []string{"cdn.jsdelivr.net", "cdnjs.cloudflare.com"}, p.externalHosts())
}

// CA-EXP-05.1 still holds inside the sandbox: a failed call to another service of the system, a 5xx of its API and
// a JavaScript error with no external script behind it are errors of the screen.
func TestEXP05_1_FailuresInsideTheSandboxStayErrors(t *testing.T) {
	p := Page{URL: "http://app:3000/panel", Status: 200, Exceptions: []string{"TypeError: x is undefined"},
		Requests: []Request{
			{Method: "GET", URL: "http://api:8000/stats", Type: "XHR", Failed: true,
				Error: "net::ERR_CONNECTION_REFUSED"},
			{Method: "POST", URL: "http://app:3000/api/save", Type: "Fetch", Status: 500},
			{Method: "GET", URL: "https://cdn.jsdelivr.net/npm/bootstrap.min.css", Type: "Stylesheet", Failed: true},
		}}
	kinds := map[ProblemKind]int{}
	for _, pr := range p.problems() {
		kinds[pr.Kind]++
	}
	assert.Equal(t, map[ProblemKind]int{ProblemJSError: 1, ProblemFailedRequest: 2}, kinds,
		"a failed stylesheet is no script: the JavaScript error stays an error")
}
