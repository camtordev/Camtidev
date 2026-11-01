//go:build acceptance

package replica_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/agent"
	"github.com/camtordev/camtidev/internal/model"
)

var demoScreens = []string{"/panel", "/clientes", "/clientes/nuevo", "/clientes/3", "/admin/usuarios"}

const bannerText = "Entorno de demostración con datos ficticios"

// visit opens a path of the replica and waits for the widget to mount.
func (d *demo) visit(path string) {
	d.t.Helper()
	d.b.open(d.replica + path)
	d.b.waitFor(`document.getElementById("camtidev-root")?.hasAttribute("data-ready") === true`, "widget on "+path)
}

func (d *demo) bannerEverywhere(t *testing.T) {
	for _, p := range demoScreens {
		d.visit(p)
		assert.Equal(t, bannerText, d.b.widget("banner"), p)
		var present bool
		d.b.eval(shadow+`.querySelector('[data-ctd=panel], [data-ctd=open]') != null`, &present)
		assert.True(t, present, "widget on %s", p)
		var injected bool
		d.b.eval(`document.querySelectorAll('script[data-camtidev]').length === 1`, &injected)
		assert.True(t, injected, "injected by the replica on %s", p)
	}
}

func (d *demo) screenNotice(t *testing.T) {
	d.visit("/clientes")
	assert.Equal(t, "Advertencia La lista se está revisando.", d.b.widget("notice"))
	d.visit("/panel")
	assert.Empty(t, d.b.widget("notice"))
}

func (d *demo) integrationNotice(t *testing.T) {
	d.visit("/panel")
	d.b.eval(`(() => { const a = document.createElement('a'); a.href = 'http://pagos.example.test/pagar';
		a.id = 'pay'; a.textContent = 'Pagar'; a.addEventListener('click', (e) => e.preventDefault());
		document.querySelector('main').appendChild(a); a.click(); return true })()`, nil)
	d.b.waitFor(shadow+`.querySelector('[data-ctd=integration]') != null`, "integration notice")
	assert.Contains(t, d.b.widget("integration"), "«pagos.example.test» está simulado")
}

func (d *demo) consoleErrors(t *testing.T) {
	hosts := []string{strings.TrimPrefix(d.replica, "http://"), strings.TrimPrefix(d.upstream, "http://")}
	d.login(d.upstream)
	d.b.takeErrors()
	for _, p := range demoScreens {
		d.b.open(d.upstream + p)
	}
	without := d.b.takeErrors(hosts...)
	for _, p := range demoScreens {
		d.visit(p)
	}
	with := d.b.takeErrors(hosts...)
	assert.Equal(t, without, with, "the widget adds no console error")
	t.Logf("console errors without widget: %v", without)
}

func (d *demo) minimized(t *testing.T) {
	d.visit("/panel")
	d.b.eval(shadow+`.querySelector('[data-ctd=minimize]').click()`, nil)
	d.b.waitFor(shadow+`.querySelector('[data-ctd=open]') != null`, "minimized")
	d.visit("/clientes")
	d.b.waitFor(shadow+`.querySelector('[data-ctd=open]') != null`, "still minimized")
	var panel bool
	d.b.eval(shadow+`.querySelector('[data-ctd=panel]') != null`, &panel)
	assert.False(t, panel, "the panel stays closed after navigating")
	d.b.eval(shadow+`.querySelector('[data-ctd=open]').click()`, nil)
	d.b.waitFor(shadow+`.querySelector('[data-ctd=panel]') != null`, "reopened")
}

// guideTarget returns the question about creating a customer on /clientes and its recorded answer.
func (d *demo) guideQuestion() agent.Question {
	q := agent.Question{Text: "¿cómo creo un cliente?", Path: "/clientes"}
	target := d.screen("/clientes/nuevo").ID
	d.record(q, map[string]any{"kind": "guide", "target": target,
		"claims": []map[string]any{{"text": "Los clientes se crean en la pantalla «Nuevo cliente».",
			"refs": []string{target}}}})
	return q
}

func (d *demo) guideSteps(t *testing.T) {
	d.guideQuestion()
	d.visit("/clientes")
	_, kind := d.b.ask("¿cómo creo un cliente?")
	require.Equal(t, string(agent.KindGuide), kind)
	d.b.waitFor(`document.querySelector('.driver-active-element') != null`, "highlight")
	var highlighted, stepElement string
	d.b.eval(`document.querySelector('.driver-active-element').textContent.trim()`, &highlighted)
	d.b.eval(shadow+`.querySelector('[data-step-element]').dataset.stepElement`, &stepElement)

	q := model.NewQuery(d.m)
	var role string
	for _, r := range d.m.Roles {
		if r.Name == "admin" {
			role = r.ID
		}
	}
	steps := expectedPath(t, d, q, role)
	require.NotEmpty(t, steps)
	assert.Equal(t, steps[0].Element, stepElement, "the step is the first transition of the graph path")
	assert.Equal(t, steps[0].ElementName, highlighted, "the highlighted element is the one of the model")
	_, err := q.ElementLocators(stepElement)
	require.NoError(t, err, "the highlighted element exists in the model")
	var n int
	d.b.eval(shadow+`.querySelectorAll('[data-ctd=steps] li').length`, &n)
	assert.Equal(t, len(steps), n)

	d.b.eval(`document.querySelector('.driver-active-element').click()`, nil)
	d.b.waitFor(`location.pathname === '/clientes/nuevo'`, "the step leads to the form")
}

// expectedPath is the shortest path of the model from the state of /clientes to /clientes/nuevo.
func expectedPath(t *testing.T, d *demo, q model.Query, role string) []model.Step {
	t.Helper()
	from, to := d.screen("/clientes").ID, d.screen("/clientes/nuevo").ID
	var best []model.Step
	for _, a := range d.m.States {
		for _, b := range d.m.States {
			if a.Screen != from || b.Screen != to {
				continue
			}
			p, err := q.ShortestPath(a.ID, b.ID, role)
			if err == nil && len(p.Steps) > 0 && (best == nil || len(p.Steps) < len(best)) {
				best = p.Steps
			}
		}
	}
	return best
}

func (d *demo) missingElement(t *testing.T) {
	d.guideQuestion()
	d.visit("/clientes")
	d.b.eval(`document.querySelectorAll('a[href="/clientes/nuevo"]').forEach((a) => a.remove())`, nil)
	_, kind := d.b.ask("¿cómo creo un cliente?")
	require.Equal(t, string(agent.KindGuide), kind)
	d.b.waitFor(shadow+`.querySelector('[data-ctd=step-missing]') != null`, "not found message")
	assert.Contains(t, d.b.widget("step-missing"), "No encuentro «Nuevo cliente» en esta pantalla")
	var active bool
	d.b.eval(`document.querySelector('.driver-active-element') != null`, &active)
	assert.False(t, active, "no other element is highlighted")
	d.b.eval(`sessionStorage.removeItem('camtidev:guide')`, nil)
}

// field returns the field of /clientes/nuevo with that name attribute.
func (d *demo) field(name string) model.Field {
	d.t.Helper()
	scr := d.screen("/clientes/nuevo").ID
	for _, f := range d.m.Fields {
		if f.Screen == scr && f.Name == name {
			return f
		}
	}
	d.t.Fatalf("field %s not in the model", name)
	return model.Field{}
}

func (d *demo) fieldExplanation(t *testing.T) {
	email := d.field("email")
	detail, err := model.NewQuery(d.m).FieldDetail(email.ID)
	require.NoError(t, err)
	refs := []string{email.ID}
	var kinds []string
	for _, r := range detail.Rules {
		refs = append(refs, r.ID)
		kinds = append(kinds, string(r.Kind))
	}
	slices.Sort(kinds)
	assert.Equal(t, []string{"email", "required"}, kinds, "rules observed in the form")
	q := agent.Question{Text: "¿Qué pide el campo correo?", Path: "/clientes/nuevo"}
	text := fmt.Sprintf("El campo «Correo electrónico» es obligatorio (%s) y debe ser un correo válido.",
		detail.Required.Value)
	d.record(q, map[string]any{"kind": "explain", "claims": []map[string]any{{"text": text, "refs": refs}}})
	d.visit("/clientes/nuevo")
	html, kind := d.b.ask(q.Text)
	assert.Equal(t, string(agent.KindExplain), kind)
	assert.Contains(t, html, "es obligatorio (true)")
	last := d.provider.Calls()[len(d.provider.Calls())-1].Messages[0].Content
	assert.Contains(t, last, `"name":"email"`)
	assert.Contains(t, last, `"required":true`)
	assert.Contains(t, last, `"kind":"required"`)
	assert.Contains(t, last, `"kind":"email"`)
}

func (d *demo) selectedElement(t *testing.T) {
	phone := d.field("phone")
	q := agent.Question{Text: "¿qué es esto?", Path: "/clientes/nuevo",
		Selection: &agent.Selection{Role: "textbox", Name: "Teléfono", Field: "phone"}}
	d.record(q, map[string]any{"kind": "explain", "claims": []map[string]any{
		{"text": "Es el campo «Teléfono» del cliente; no es obligatorio.", "refs": []string{phone.ID}}}})
	d.visit("/clientes/nuevo")
	d.b.eval(shadow+`.querySelector('[data-ctd=select]').click()`, nil)
	d.b.eval(`document.getElementById('f-phone').click()`, nil)
	html, kind := d.b.ask(q.Text)
	require.Equal(t, string(agent.KindExplain), kind, html)
	assert.Contains(t, html, "Teléfono")
	last := d.provider.Calls()[len(d.provider.Calls())-1].Messages[0].Content
	assert.Contains(t, last, `"selected":{"id":"`+phone.Element+`"`)
}

func (d *demo) screenPurpose(t *testing.T) {
	scr := d.screen("/clientes/nuevo")
	q := agent.Question{Text: "¿para qué sirve esta pantalla?", Path: "/clientes/nuevo"}
	d.record(q, map[string]any{"kind": "explain", "claims": []map[string]any{
		{"text": scr.Descriptions["es"], "refs": []string{scr.ID}}}})
	d.visit("/clientes/nuevo")
	html, kind := d.b.ask(q.Text)
	assert.Equal(t, string(agent.KindExplain), kind)
	assert.Contains(t, html, "Alta de clientes nuevos (texto editado por el dev).")
	last := d.provider.Calls()[len(d.provider.Calls())-1].Messages[0].Content
	assert.Contains(t, last, `"description":"Alta de clientes nuevos (texto editado por el dev)."`)
}

func (d *demo) abstention(t *testing.T) {
	q := agent.Question{Text: "¿Cómo exporto a Excel?", Path: "/clientes"}
	d.record(q, map[string]any{"kind": "unknown"})
	d.visit("/clientes")
	html, kind := d.b.ask(q.Text)
	assert.Equal(t, string(agent.KindUnknown), kind)
	assert.Contains(t, html, "No lo sé")
}

func (d *demo) sanitized(t *testing.T) {
	scr := d.screen("/panel")
	q := agent.Question{Text: "muéstrame un ejemplo", Path: "/panel"}
	evil := `<script>window.__pwned = 1</script> [enlace](javascript:window.__pwned=2) ` +
		`<img src=x onerror="window.__pwned=3">`
	d.record(q, map[string]any{"kind": "explain", "claims": []map[string]any{{"text": evil, "refs": []string{scr.ID}}}})
	d.visit("/panel")
	html, kind := d.b.ask(q.Text)
	require.Equal(t, string(agent.KindExplain), kind)
	var pwned bool
	d.b.eval(`window.__pwned !== undefined`, &pwned)
	assert.False(t, pwned, "no script ran")
	assert.NotContains(t, html, "<script")
	assert.NotContains(t, html, "<img")
	assert.NotContains(t, html, `href="javascript:`)
	assert.Contains(t, html, "&lt;script&gt;", "shown as escaped text")
}
