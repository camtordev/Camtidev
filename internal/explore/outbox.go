package explore

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/simulators/mail"
)

// outboxOf returns the mail of the system, or nil when its recipe has no mail catcher.
func outboxOf(sys seed.System, rc recipe.Recipe) Outbox {
	for _, s := range rc.Services {
		if s.Kind == recipe.KindMail {
			base := "http://127.0.0.1:" + strconv.Itoa(sandbox.MailUIPort)
			return caughtMail{mail.New(base, &http.Client{Transport: inside{sys: sys, service: s.Name}})}
		}
	}
	return nil
}

type caughtMail struct{ client *mail.Client }

func (c caughtMail) Links(ctx context.Context) ([]string, error) {
	messages, err := c.client.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, m := range messages {
		out = append(out, m.Links...)
	}
	return out, nil
}

// inside makes the requests from the container of a service: the network of the sandbox is closed, and publishes no
// port of the mail catcher.
type inside struct {
	sys     seed.System
	service string
}

func (t inside) RoundTrip(req *http.Request) (*http.Response, error) {
	out, err := t.sys.Exec(req.Context(), t.service, nil, "wget", "-q", "-O", "-", req.URL.String())
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: http.StatusOK, Request: req,
		Body: io.NopCloser(bytes.NewReader([]byte(out)))}, nil
}
