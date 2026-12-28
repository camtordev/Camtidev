package sandbox

import (
	"context"
	"net/http"
	"time"
)

// homeFails is an application that runs but whose home page answers with an error of the server.
type homeFails struct {
	// Answers is another path of the application that answers without one.
	Answers string
}

func (e *homeFails) Error() string { return "the home page fails, but " + e.Answers + " answers" }

// failedChecks is how many failed checks of the home page pass before trying other paths: a slow start is not an error.
const failedChecks = 12

// UnknownPath is a page that no application has. As the health path of a system it says that nothing better answers:
// its home page and its login fail.
const UnknownPath = "/bunji-health-check"

// otherPaths are tried when the home page fails: the usual login and a page that no application has, whose 404 proves
// that the application answers.
var otherPaths = []string{"/login", UnknownPath}

// homeWatch looks for another path that answers while the home page fails. A shop whose home page reads its categories
// fails while its database is empty, and the data is loaded only after the system starts: waiting for the home page, it
// never would be. The criterion is the same, an answer below 500 (CA-EJE-06.2); a path that the dev chose is kept.
type homeWatch struct {
	client *http.Client
	url    string
	off    bool
	times  int
}

func newHomeWatch(c Checker, url, path string) *homeWatch {
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &homeWatch{client: client, url: url, off: path != "/"}
}

// check returns a *homeFails when the home page has failed for a while and another path answers.
func (w *homeWatch) check(ctx context.Context) error {
	if w.times++; w.off || w.times < failedChecks {
		return nil
	}
	home, err := look(ctx, w.client, w.url+"/")
	if err != nil {
		return nil
	}
	// The gateway answers this way for an application that is not up, and for one that cut the connection when its home
	// page failed (flasky). The other paths tell them apart: what the gateway says by itself has no body.
	byGateway := home.status == http.StatusBadGateway || home.status == http.StatusServiceUnavailable ||
		home.status == http.StatusGatewayTimeout
	for _, p := range otherPaths {
		other, err := look(ctx, w.client, w.url+p)
		if err == nil && other.status < http.StatusInternalServerError && (other.body || !byGateway) {
			return &homeFails{Answers: p}
		}
	}
	return nil
}
