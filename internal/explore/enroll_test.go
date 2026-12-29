package explore_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
)

// newApp is an application that nobody has used yet: every page ends in its installer, which asks for the terms, the
// database and the administrator, and then it has a sign-up.
type newApp struct {
	step     int // the step of the installer; past the last one it is installed
	accepted bool
	users    map[string]string
	sent     []map[string]string
}

const appBase = "http://app.test"

func (a *newApp) Open(context.Context) (explore.Tab, error) { return &appTab{app: a}, nil }

type appTab struct {
	explore.Tab
	app *newApp
	at  string
}

func appField(name, typ, form string, required bool) explore.Element {
	return explore.Element{Tag: "input", Type: typ, Field: name, Form: form, Required: required, Selector: "#" + name}
}

func (t *appTab) page(path string) explore.Page {
	a, submit := t.app, explore.Element{Tag: "button", Type: "submit", Form: "form", Name: "Next", Selector: "#go"}
	t.at = path
	if a.step < 3 && !strings.HasPrefix(path, "/begin") {
		t.at = "/begin/" + []string{"terms", "store", "owner"}[a.step]
	}
	p := explore.Page{URL: appBase + t.at, Status: 200, Fingerprint: t.at}
	switch t.at {
	case "/begin/terms":
		p.Elements = []explore.Element{{Tag: "a", Href: appBase + "/begin/terms", Name: "English", Selector: "#en"},
			appField("terms", "checkbox", "form", true), submit}
	case "/begin/store":
		p.Elements = []explore.Element{appField("db_host", "text", "form", true),
			appField("db_name", "text", "form", true),
			appField("db_password", "password", "form", false),
			{Tag: "button", Type: "button", Name: "Back", Selector: "#back"},
			{Tag: "button", Type: "button", Name: "Save", Selector: "#go"}}
	case "/begin/owner":
		p.Elements = []explore.Element{appField("email", "email", "form", true),
			appField("password", "password", "form", true),
			appField("password_confirmation", "password", "form", true), submit}
	case "/login":
		p.Elements = []explore.Element{appField("email", "email", "form", true),
			appField("password", "password", "form", true),
			{Tag: "button", Type: "submit", Form: "form", Name: "Log in", Selector: "#go"},
			{Tag: "a", Href: appBase + "/register", Name: "Register", Selector: "#reg"}}
	case "/register":
		p.Elements = []explore.Element{appField("email", "email", "form", true),
			appField("password", "password", "form", true),
			appField("password_confirmation", "password", "form", true),
			{Tag: "button", Type: "submit", Form: "form", Name: "Register", Selector: "#go"}}
	}
	return p
}

func (t *appTab) Visit(_ context.Context, url string) (explore.Page, error) {
	return t.page(strings.TrimPrefix(url, appBase)), nil
}

func (t *appTab) Click(_ context.Context, selector string) (explore.Page, error) {
	t.app.accepted = t.app.accepted || selector == "#terms"
	return t.page(t.at), nil
}

func (t *appTab) Submit(_ context.Context, fills []explore.Fill, by string) (explore.Page, error) {
	if by == "#back" { // it shows now what was written in it
		p := t.page("/begin/terms")
		p.Fingerprint += " filled"
		return p, nil
	}
	got := map[string]string{}
	for _, f := range fills {
		got[strings.TrimPrefix(f.Selector, "#")] = f.Value
	}
	t.app.sent = append(t.app.sent, got)
	switch {
	case t.at == "/begin/terms" && !t.app.accepted, t.at == "/begin/store" && got["db_host"] != "db":
		return t.page(t.at), nil
	case strings.HasPrefix(t.at, "/begin"):
		t.app.step++
	}
	if t.at == "/begin/owner" || t.at == "/register" {
		t.app.users[got["email"]] = got["password"]
	}
	return t.page("/login"), nil
}

func (t *appTab) Close(context.Context) error { return nil }

func enrollInput() explore.Input {
	return explore.Input{BaseURL: appBase, Routes: []string{"/login", "/orders", "/clients", "/reports"},
		Database: &explore.Connection{Host: "db", Port: "5432", Name: "app", User: "u", Password: "p"},
		Roles: []explore.Role{{Name: "admin", Login: "a@b.test", Password: "One-1"},
			{Name: "clerk", Login: "c@b.test", Password: "Two-2"}}}
}

// CA-EXP-01.1: the page that stands in front of every other one is passed as a person would, whatever its address is
// called: its terms are accepted, the database of the sandbox is written and the administrator is the one of the dev.
func TestEXP01_1_GateOfANewApplication(t *testing.T) {
	app := &newApp{users: map[string]string{}}
	got, err := explore.New(explore.Deps{Browser: app}).Enroll(context.Background(), enrollInput())

	require.NoError(t, err)
	assert.Equal(t, explore.Enrolled{Gate: "/begin/terms", Passed: true}, got)
	assert.Equal(t, map[string]string{"a@b.test": "One-1"}, app.users)
	assert.Equal(t, map[string]string{"db_host": "db", "db_name": "app", "db_password": "p"}, app.sent[1])
}

// CA-EXP-01.1: without a gate, each role sends the sign-up of the application with its own login and password. The
// login, to which every private page leads, is not a gate.
func TestEXP01_1_SignUpOfEachRole(t *testing.T) {
	app := &newApp{step: 3, users: map[string]string{}}
	in := enrollInput()
	in.Routes = []string{"/login"}
	got, err := explore.New(explore.Deps{Browser: app}).Enroll(context.Background(), in)

	require.NoError(t, err)
	assert.Equal(t, explore.Enrolled{SignedUp: []string{"admin", "clerk"}}, got)
	assert.Equal(t, map[string]string{"a@b.test": "One-1", "c@b.test": "Two-2"}, app.users)
}
