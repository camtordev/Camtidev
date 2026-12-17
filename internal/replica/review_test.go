package replica_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/model/modeltest"
)

// CA-REV-01.3 (replica side): a route of blocked.json gets the "not available" page instead of the app.
func TestREV01_3_BlockedRouteIsNotShown(t *testing.T) {
	e := newEnv(t, envOptions{blocked: []model.BlockedRoute{{Route: "/customers/{id}", Method: "GET"}}})
	c := e.session()
	resp := e.get(c, "/customers/7")
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Contains(t, body(t, resp), "no está disponible")
	assert.Equal(t, http.StatusOK, e.get(c, "/customers").StatusCode)
	assert.Equal(t, http.StatusOK, e.get(c, "/customers/7/edit").StatusCode)
}

// T-REV-04.1 (replica side): the message of the dev on a visible screen is shown as a note.
func TestREV04_1_MessageOnVisibleScreen(t *testing.T) {
	m := modeltest.FLAR(t)
	for i := range m.Screens {
		if m.Screens[i].Route == "/customers" {
			m.Screens[i].DevMessage = map[string]string{"es": "el cálculo del total está en revisión"}
		}
	}
	e := newEnv(t, envOptions{model: m})
	n := pageConfig(t, body(t, e.get(e.session(), "/customers")))["notice"].(map[string]any)
	assert.Equal(t, "note", n["kind"])
	assert.Equal(t, "Nota del equipo", n["label"])
	assert.Equal(t, "el cálculo del total está en revisión", n["message"])
}
