package mail_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/camtordev/bunji/internal/simulators/mail"
)

func catcher(t *testing.T) *mail.Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/messages", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"messages":[{"ID":"b","Subject":"Reset your password"},
{"ID":"a","Subject":"Welcome"}]}`))
	})
	mux.HandleFunc("GET /api/v1/message/b", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ID":"b","Subject":"Reset your password","To":[{"Address":"ana@example.test"}],
"Text":"Open https://app.test/reset?token=abc123. Your code is 482913, valid 10 minutes.",
"HTML":"<a href=\"https://app.test/reset?token=abc123\">reset</a>"}`))
	})
	mux.HandleFunc("GET /api/v1/message/a", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ID":"a","Subject":"Welcome","Text":"Hi"}`))
	})
	mux.HandleFunc("DELETE /api/v1/messages", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return mail.New(srv.URL, srv.Client())
}

func TestSIM03_2_RecoveryLinkAndCodeFromTheAPI(t *testing.T) {
	m, err := catcher(t).Latest(context.Background(), "reset")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Links, []string{"https://app.test/reset?token=abc123"}) {
		t.Fatalf("links = %v", m.Links)
	}
	if !slices.Equal(m.Codes, []string{"482913"}) || !slices.Equal(m.To, []string{"ana@example.test"}) {
		t.Fatalf("codes = %v to = %v", m.Codes, m.To)
	}
}

func TestListClearAndMissing(t *testing.T) {
	c := catcher(t)
	msgs, err := c.List(context.Background())
	if err != nil || len(msgs) != 2 || msgs[1].Subject != "Welcome" {
		t.Fatalf("list = %+v %v", msgs, err)
	}
	if _, err := c.Latest(context.Background(), "invoice"); !errors.Is(err, mail.ErrNoMessage) {
		t.Fatalf("err = %v", err)
	}
	if err := c.Clear(context.Background()); err != nil {
		t.Fatal(err)
	}
}
