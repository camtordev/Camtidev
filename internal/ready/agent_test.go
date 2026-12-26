package ready_test

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/ready"
	"github.com/camtordev/bunji/internal/seed"
)

// model answers in order, the last answer repeating, and keeps what it was told.
type model struct {
	answers []string
	calls   []llm.Call
}

func (m *model) Name() string { return "model" }

func (m *model) Call(_ context.Context, c llm.Call) (llm.Result, error) {
	m.calls = append(m.calls, c)
	return llm.Result{Text: m.answers[min(len(m.calls), len(m.answers))-1], Model: c.Model}, nil
}

func (m *model) told() string {
	var b strings.Builder
	for _, c := range m.calls {
		for _, x := range c.Messages {
			b.WriteString(x.Content + "\n")
		}
	}
	return b.String()
}

// shop is an application whose users exist once a command creates them.
type shop struct {
	commands []string
	env      map[string]string
	users    map[string]string
	checks   int
	// rejection is why a login fails, and log is what the application wrote.
	rejection, log string
}

func (s *shop) Exec(_ context.Context, _ string, env map[string]string, command ...string) (string, error) {
	s.commands, s.env = append(s.commands, command[len(command)-1]), env
	switch command[len(command)-1] {
	case "create":
		s.users[env["BUNJI_LOGIN_ADMIN"]] = env["BUNJI_PASSWORD_ADMIN"]
	case "broken":
		return "Traceback\nKeyError: 'x'\n", errors.New("exit status 1")
	}
	return "done", nil
}

func (s *shop) Restart(_ context.Context, component string) error {
	s.commands = append(s.commands, "restart "+component)
	return nil
}

func (s *shop) Logs(context.Context, string) (string, error) { return s.log, nil }

func (s *shop) Check(_ context.Context, users []seed.UserRecord) ([]explore.Login, error) {
	s.checks++
	var out []explore.Login
	for _, u := range users {
		pass, ok := s.users[u.Login]
		l := explore.Login{Role: u.Role, Login: u.Login, OK: ok && pass == u.Password, Page: "/login"}
		if !l.OK {
			l.Error = cmp.Or(s.rejection, "login rejected")
		}
		out = append(out, l)
	}
	return out, nil
}

const secret = "Demo-pass-2026"

func leave(t *testing.T, answers ...string) (ready.Outcome, *model, *shop) {
	t.Helper()
	return leaveShop(t, &shop{users: map[string]string{"owner@shop.test": "owner-pass"}}, answers...)
}

func leaveShop(t *testing.T, s *shop, answers ...string) (ready.Outcome, *model, *shop) {
	t.Helper()
	m := &model{answers: answers}
	gw, err := llm.New(llm.Config{Model: "m"}, llm.Deps{Provider: m})
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "users.py"), []byte("def add(mail): ...\n"), 0o600))
	task := ready.Task{SrcDir: dir, App: "app", Components: []string{"app", "db"},
		Users: []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: secret}}}
	out, err := ready.New(gw, nil).Leave(context.Background(), task, s, s)
	require.NoError(t, err)
	return out, m, s
}

// CA-DAT-04.1 (D-25): the model finds how the users are kept, a command creates the one that is missing and the browser
// confirms it. The passwords never reach the model, and the command is kept to review it and to run it again.
func TestDAT04_1_AgentCreatesTheUser(t *testing.T) {
	out, m, s := leave(t, `{"why":"see the users","look":[{"read":"users.py"}]}`,
		`{"why":"create it","run":{"component":"app","command":"create","changes":true}}`,
		`{"why":"ready","check":true}`)

	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, []ready.Command{{Component: "app", Command: "create", Why: "create it"}}, out.Commands)
	assert.Equal(t, 2, s.checks)
	assert.Contains(t, m.told(), "def add(mail)")
	assert.Contains(t, m.calls[0].Messages[0].Content, "BUNJI_LOGIN_ADMIN, BUNJI_PASSWORD_ADMIN")
	assert.Contains(t, m.calls[0].Messages[0].Content, "users.py", "the files of the project are listed from the start")
	assert.NotContains(t, m.told(), secret)
	assert.Empty(t, out.Stopped)
}

// The user may be in the data of the project already, with a password that the project has.
func TestDAT04_1_AgentUsesTheUserOfTheProject(t *testing.T) {
	out, _, _ := leave(t, `{"use_login":{"role":"admin","login":"owner@shop.test","password":"owner-pass"}}`,
		`{"check":true}`)

	assert.True(t, out.Logins[0].OK)
	assert.Equal(t, "owner@shop.test", out.Users[0].Login)
	assert.Empty(t, out.Commands)
}

// A user who enters by another door keeps its credentials; the door is an address of the application.
func TestDAT04_1_AgentSaysWhereAUserEnters(t *testing.T) {
	out, m, _ := leave(t, `{"use_login":{"role":"admin","page":"//evil.test/login"}}`,
		`{"use_login":{"role":"admin","page":"/staff/login"}}`, `{"stop":"no more"}`)

	assert.Equal(t, "ana@shop.test", out.Users[0].Login)
	assert.Equal(t, secret, out.Users[0].Password)
	assert.Equal(t, "/staff/login", out.Users[0].Page)
	assert.Contains(t, m.told(), "a path of the application")
}

// D-25: what the model asks for has limits: only the containers of the application, no check of security turned off,
// and a number of steps. An application that is not left ready is no error.
func TestDAT04_LimitsOfTheAgent(t *testing.T) {
	out, m, s := leave(t, `{"run":{"component":"host","command":"rm","changes":true}}`,
		`{"run":{"component":"app","command":"pip install --trusted-host x y","changes":true}}`,
		`{"run":{"component":"app","command":"broken","changes":true}}`, `{"nothing":1}`, `{"stop":"no way in"}`)

	assert.False(t, out.Logins[0].OK)
	assert.Equal(t, "no way in", out.Stopped)
	assert.Equal(t, []string{"broken"}, s.commands)
	assert.Empty(t, out.Commands)
	assert.Contains(t, m.told(), "KeyError: 'x'")
	assert.Equal(t, 2, s.checks, "once more after the last change")

	out, m, _ = leave(t, `{"look":[{"list":"."}]}`)
	assert.Len(t, m.calls, 24)
	assert.Contains(t, out.Stopped, "limit")
}

// An application where everybody enters does not need the model.
func TestDAT04_ReadyWithoutTheModel(t *testing.T) {
	m, s := &model{}, &shop{users: map[string]string{"ana@shop.test": secret}}
	gw, err := llm.New(llm.Config{Model: "m"}, llm.Deps{Provider: m})
	require.NoError(t, err)

	out, err := ready.New(gw, nil).Leave(context.Background(),
		ready.Task{Users: []seed.UserRecord{{Role: "admin", Login: "ana@shop.test", Password: secret}}}, s, s)

	require.NoError(t, err)
	assert.True(t, out.Logins[0].OK)
	assert.Empty(t, m.calls)
}

// When the application itself fails at the login, the browser only sees it, so the model is told what the application
// wrote; a wrong password does not need its log.
func TestDAT04_1_AgentSeesWhyTheServerFails(t *testing.T) {
	log := "app-1 | started\napp-1 | error: relation \"users\" does not exist\n"

	_, m, _ := leaveShop(t, &shop{rejection: "login rejected: HTTP 500 at /login", log: log}, `{"stop":"x"}`)
	assert.Contains(t, m.told(), `relation "users" does not exist`)

	_, m, _ = leaveShop(t, &shop{log: log}, `{"stop":"x"}`)
	assert.NotContains(t, m.told(), "relation")
}

// The exit code of a command is only the one of its last part: a migration piped to tail ends well when it fails.
func TestDAT04_1_AgentIsToldWhatTheExitCodeMeans(t *testing.T) {
	_, m, _ := leave(t, `{"run":{"component":"app","command":"migrate | tail -5","changes":true}}`, `{"stop":"x"}`)
	assert.Contains(t, m.told(), "read in the output")

	_, m, _ = leave(t, `{"run":{"component":"app","command":"migrate || exit 1","changes":true}}`, `{"stop":"x"}`)
	assert.NotContains(t, m.told(), "read in the output")
	assert.Contains(t, m.told(), "it ended well")
}

// What the application only reads when it starts needs a restart, that is kept with the commands to do it again.
func TestDAT04_1_AgentRestartsAContainer(t *testing.T) {
	out, m, s := leave(t, `{"restart":{"component":"host"}}`,
		`{"why":"new client","restart":{"component":"app"}}`, `{"stop":"x"}`)

	assert.Equal(t, []string{"restart app"}, s.commands)
	assert.Equal(t, []ready.Command{{Component: "app", Restart: true, Why: "new client"}}, out.Commands)
	assert.Contains(t, m.told(), "no container called host")
}
