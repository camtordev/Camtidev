package chat

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	bundled "github.com/camtordev/bunji/i18n"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/llm"
)

func shop() *bto.Brain {
	both := func(r bto.Record) bto.Record {
		r.Status, r.Src = bto.Both, []bto.Source{{From: "code", Ref: "a.py:1"}}
		return r
	}
	everyone := []string{"role:admin", "role:staff"}
	return &bto.Brain{Manifest: bto.Manifest{Name: "shop", Lang: "es"}, Records: []bto.Record{
		both(bto.Record{ID: "role:admin", Kind: "role", Name: "admin"}),
		both(bto.Record{ID: "role:staff", Kind: "role", Name: "staff"}),
		both(bto.Record{ID: "screen:/", Kind: "screen", Route: "/", Title: "Panel"}),
		both(bto.Record{ID: "screen:/clients", Kind: "screen", Route: "/clients", Title: "Clientes",
			Purpose: &bto.Text{Text: "Aquí se ven los clientes.", Status: bto.AI}}),
		both(bto.Record{ID: "screen:/clients/new", Kind: "screen", Route: "/clients/new", Title: "Nuevo cliente",
			Access: map[string]string{"admin": "yes", "staff": "no"}}),
		both(bto.Record{ID: "element:/#link:Clientes", Kind: "element", Type: "link", Screen: "screen:/",
			Name: "Clientes", GoesTo: "screen:/clients", Roles: everyone}),
		both(bto.Record{ID: "element:/clients#link:Agregar", Kind: "element", Type: "link", Screen: "screen:/clients",
			Name: "Agregar", GoesTo: "screen:/clients/new", Roles: []string{"role:admin"}}),
		both(bto.Record{ID: "field:/clients/new#email", Kind: "field", Screen: "screen:/clients/new", Name: "email",
			Label: "Correo electrónico:", Type: "email"}),
		both(bto.Record{ID: "rule:/clients/new#email:unique", Kind: "rule", Field: "field:/clients/new#email",
			Type: "unique", Message: "Ese correo ya existe"}),
		both(bto.Record{ID: "rule:/clients/new#email:maxLength", Kind: "rule", Field: "field:/clients/new#email",
			Type: "maxLength", Value: "80"}),
		both(bto.Record{ID: "element:/clients/new#button:Guardar", Kind: "element", Type: "button",
			Screen: "screen:/clients/new", Name: "Guardar", Submits: "POST /clients", Roles: []string{"role:admin"},
			Fills: []string{"field:/clients/new#email"}}),
		{ID: "task:/clients/new#button:Guardar", Kind: "task", Status: bto.App, Src: []bto.Source{{From: "app"}},
			Title: "Nuevo cliente: Guardar", Purpose: &bto.Text{Text: "Crear un cliente", Status: bto.AI},
			Role: "role:admin", Roles: []string{"role:admin"},
			Steps: []bto.Step{{On: "element:/#link:Clientes"}, {On: "element:/clients#link:Agregar"},
				{On: "field:/clients/new#email"}, {On: "element:/clients/new#button:Guardar"}}},
	}}
}

type model struct {
	replies []string
	asked   []string
	err     error
}

func (m *model) Complete(_ context.Context, r llm.Request) (llm.Response, error) {
	m.asked = append(m.asked, r.Messages[0].Content)
	if m.err != nil {
		return llm.Response{}, m.err
	}
	text := m.replies[0]
	if len(m.replies) > 1 {
		m.replies = m.replies[1:]
	}
	return llm.Response{Text: text, Model: "m"}, nil
}

func assistant(t *testing.T, gw llm.Gateway) *Assistant {
	t.Helper()
	tr, err := i18n.New(bundled.Files())
	require.NoError(t, err)
	return New(shop(), Options{LLM: gw, Tr: tr})
}

func texts(steps []Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Text)
	}
	return out
}

func TestAnswersWithoutAModel(t *testing.T) {
	a := assistant(t, nil)
	how := a.Ask(t.Context(), Question{Text: "¿Cómo creo un cliente?"})
	assert.Equal(t, []string{"Pulsa «Clientes»", "Pulsa «Agregar»",
		"Completa «Correo electrónico» (no puede repetirse («Ese correo ya existe»); máximo 80 caracteres)",
		"Pulsa «Guardar»"}, texts(how.Steps))
	assert.Equal(t, "/clients/new", how.Screen)
	near := a.Ask(t.Context(), Question{Text: "¿Cómo creo un cliente?", Screen: "/clients"})
	assert.Equal(t, "Pulsa «Agregar»", near.Steps[0].Text, "the guide begins where the person is")

	other := a.Ask(t.Context(), Question{Text: "¿Cómo elimino un cliente?"})
	assert.Empty(t, other.Steps, "the steps of another task are worse than none")

	who := a.Ask(t.Context(), Question{Text: "¿quién puede entrar a nuevo cliente?"})
	assert.Contains(t, who.Text, "Pueden entrar: admin.")
	rule := a.Ask(t.Context(), Question{Text: "qué formato debe tener el correo"})
	assert.Contains(t, rule.Text, "Ese correo ya existe")
	assert.False(t, a.Ask(t.Context(), Question{Text: "¿cuánto cuesta el plan premium?"}).Known)
	assert.False(t, a.Ask(t.Context(), Question{Text: "  "}).Known)
}

func TestTheModelWritesAndBunjiChecks(t *testing.T) {
	ok := `{"answer":"El correo admite 80 caracteres.","sources":["field:/clients/new#email"],` +
		`"guide":"task:/clients/new#button:Guardar"}`
	m := &model{replies: []string{`{"look":["screen:/clients/new"]}`, ok}}
	got := assistant(t, m).Ask(t.Context(), Question{Text: "zzz"})
	assert.True(t, got.Known)
	assert.Len(t, got.Steps, 4, "the steps come from the map")
	assert.Equal(t, "m", got.Model)
	require.Len(t, m.asked, 2)
	assert.NotContains(t, m.asked[0], "Ese correo ya existe", "the first question has only the list")
	assert.Contains(t, m.asked[1], "Ese correo ya existe")
	assert.NotContains(t, m.asked[1], "a.py", "no place of the code is sent")

	for name, reply := range map[string]string{
		"without sources":     `{"answer":"Sí.","sources":[]}`,
		"an invented source":  `{"answer":"Sí.","sources":["screen:/nothing"]}`,
		"an invented number":  `{"answer":"Admite 300 caracteres.","sources":["field:/clients/new#email"]}`,
		"it does not know it": `{"unknown":true}`,
	} {
		m := &model{replies: []string{reply}}
		assert.False(t, assistant(t, m).Ask(t.Context(), Question{Text: "correo"}).Known, name)
	}
	for _, m := range []*model{{err: errors.New("down")}, {replies: []string{"no JSON"}}} {
		assert.Contains(t, assistant(t, m).Ask(t.Context(), Question{Text: "correo"}).Text, "Ese correo ya existe",
			"when the model fails the fixed phrases answer")
	}
}

func TestServer(t *testing.T) {
	srv := httptest.NewServer(assistant(t, nil).Handler([]byte("<h1>page</h1>"), "127.0.0.1"))
	defer srv.Close()
	do := func(method, path, body, host string) (int, string) {
		req, err := http.NewRequestWithContext(t.Context(), method, srv.URL+path, strings.NewReader(body))
		require.NoError(t, err)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if host != "" {
			req.Host = host
		}
		res, err := srv.Client().Do(req)
		require.NoError(t, err)
		defer func() { _ = res.Body.Close() }()
		var out strings.Builder
		buf := make([]byte, 64<<10)
		for n, err := res.Body.Read(buf); n > 0 || err == nil; n, err = res.Body.Read(buf) {
			out.Write(buf[:n])
		}
		return res.StatusCode, out.String()
	}
	code, body := do("POST", "/api/ask", `{"question":"¿cómo creo un cliente?"}`, "")
	require.Equal(t, http.StatusOK, code)
	var a Answer
	require.NoError(t, json.Unmarshal([]byte(body), &a))
	assert.Len(t, a.Steps, 4)
	_, body = do("GET", "/api/topics/screen:/clients/new", "", "")
	assert.Contains(t, body, "Ese correo ya existe")
	_, body = do("GET", "/api/map", "", "")
	assert.Contains(t, body, `"roles":["admin","staff"]`)
	_, body = do("GET", "/api/search?q=clientes", "", "")
	assert.Contains(t, body, "screen:/clients")
	code, _ = do("GET", "/api/topics/screen:/none", "", "")
	assert.Equal(t, http.StatusNotFound, code)
	code, _ = do("GET", "/api/map", "", "evil.example")
	assert.Equal(t, http.StatusForbidden, code, "a page of Internet cannot reach it with another name")
	code, _ = do("POST", "/api/ask", "{", "")
	assert.Equal(t, http.StatusBadRequest, code)
}

// An answer that cites a screen of the list whose detail was not sent is asked again with it.
func TestAnswerFromANameIsAskedAgainWithTheDetail(t *testing.T) {
	m := &model{replies: []string{`{"answer":"En Nuevo cliente.","sources":["screen:/clients/new"]}`,
		`{"answer":"En Nuevo cliente, con su correo.","sources":["screen:/clients/new"]}`}}
	got := assistant(t, m).Ask(t.Context(), Question{Text: "zzz"})
	require.Len(t, m.asked, 2)
	assert.Contains(t, m.asked[1], "Ese correo ya existe")
	assert.Equal(t, "En Nuevo cliente, con su correo.", got.Text)
}
