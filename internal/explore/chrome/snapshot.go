package chrome

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"github.com/camtordev/bunji/internal/explore"
)

// interactiveRoles are the accessible roles recorded as elements.
var interactiveRoles = map[string]bool{
	"link": true, "button": true, "textbox": true, "searchbox": true, "combobox": true, "listbox": true,
	"checkbox": true, "radio": true, "switch": true, "tab": true, "menuitem": true, "slider": true,
	"spinbutton": true, "menuitemcheckbox": true, "menuitemradio": true,
	// The pickers of the browser, with the names that Chrome gives them.
	"Date": true, "DateTime": true, "InputTime": true, "ColorWell": true,
}

// namedRoles keep their name in the fingerprint: they describe the structure, not the data.
var namedRoles = map[string]bool{
	"button": true, "textbox": true, "searchbox": true, "combobox": true, "checkbox": true, "radio": true,
	"switch": true, "tab": true, "columnheader": true, "menuitem": true, "spinbutton": true, "slider": true,
}

// structureRoles count in the fingerprint by role only.
var structureRoles = map[string]bool{
	"heading": true, "navigation": true, "main": true, "form": true, "table": true, "dialog": true,
	"tablist": true, "tabpanel": true, "banner": true, "contentinfo": true, "list": true, "img": true,
}

// axNode is the part of an accessibility node the snapshot uses.
type axNode struct {
	role, name string
	backend    int64
}

// snapshot reads the elements, text, fingerprint and screenshot of the current page.
func snapshot(ctx context.Context, p *explore.Page) error {
	tree, err := chromedp.Call(ctx, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	if err != nil {
		return fmt.Errorf("chrome: accessibility tree: %w", err)
	}
	nodes := axNodes(tree.Nodes)
	p.Fingerprint = fingerprint(nodes)
	p.Coarse = coarseFingerprint(nodes)
	p.Dialog = hasDialog(nodes)
	p.Blank = blank(nodes)
	html, err := chromedp.Run(ctx, chromedp.Evaluate[bool](isHTMLScript))
	if err != nil {
		return fmt.Errorf("chrome: content type: %w", err)
	}
	if html {
		if err := elements(ctx, nodes, p); err != nil {
			return err
		}
	}
	if p.Title, err = chromedp.Run(ctx, chromedp.Title()); err != nil {
		return fmt.Errorf("chrome: title: %w", err)
	}
	if p.Text, err = chromedp.Run(ctx, chromedp.Evaluate[[]string](textScript)); err != nil {
		return fmt.Errorf("chrome: text: %w", err)
	}
	if p.Lang, err = chromedp.Run(ctx, chromedp.Evaluate[string](langScript)); err != nil {
		return fmt.Errorf("chrome: lang: %w", err)
	}
	if p.HiddenLinks, err = chromedp.Run(ctx, chromedp.Evaluate[[]explore.HiddenLink](hiddenLinksScript)); err != nil {
		return fmt.Errorf("chrome: hidden links: %w", err)
	}
	if p.Screenshot, err = chromedp.Run(ctx, chromedp.CaptureScreenshot()); err != nil {
		return fmt.Errorf("chrome: screenshot: %w", err)
	}
	return nil
}

// elements describes the interactive nodes of the page and its hidden controls.
func elements(ctx context.Context, nodes []axNode, p *explore.Page) error {
	var shown []axNode
	for _, n := range nodes {
		if interactiveRoles[n.role] && n.backend != 0 {
			shown = append(shown, n)
		}
	}
	if err := describeAll(ctx, shown, p); err != nil {
		return err
	}
	if err := hiddenControls(ctx, p); err != nil {
		return err
	}
	explore.MarkScripted(p.Elements)
	return nil
}

func axNodes(raw []*accessibility.Node) []axNode {
	out := make([]axNode, 0, len(raw))
	for _, n := range raw {
		if n.Ignored {
			continue
		}
		out = append(out, axNode{role: axString(n.Role), name: strings.TrimSpace(axString(n.Name)),
			backend: int64(n.BackendDOMNodeID)})
	}
	return out
}

// axString decodes the JSON value of an accessibility property.
func axString(v *accessibility.Value) string {
	if v == nil || len(v.Value) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(v.Value, &s); err != nil {
		return ""
	}
	return s
}

// fingerprint is the SHA-256 of the structure of the tree: roles of structural nodes and role plus
// name of controls, never the text, links or values, which hold data.
func fingerprint(nodes []axNode) string {
	var b strings.Builder
	for _, n := range nodes {
		switch {
		case namedRoles[n.role]:
			fmt.Fprintf(&b, "%s|%s\n", n.role, n.name)
		case structureRoles[n.role]:
			fmt.Fprintf(&b, "%s\n", n.role)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// coarseFingerprint is the SHA-256 of the roles of the structure and the controls, without any
// name: two tabs with the same kind of controls have the same coarse fingerprint (HU-EXP-02).
func coarseFingerprint(nodes []axNode) string {
	var b strings.Builder
	for _, n := range nodes {
		if namedRoles[n.role] || structureRoles[n.role] || n.role == "alertdialog" || n.role == "menu" ||
			n.role == "listbox" {
			fmt.Fprintf(&b, "%s\n", n.role)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// hasDialog reports an open dialog in the tree.
func hasDialog(nodes []axNode) bool {
	for _, n := range nodes {
		if n.role == "dialog" || n.role == "alertdialog" {
			return true
		}
	}
	return false
}

// blank reports a tree without text, controls or images after the load.
func blank(nodes []axNode) bool {
	for _, n := range nodes {
		if (n.role == "StaticText" && n.name != "") || interactiveRoles[n.role] || n.role == "img" {
			return false
		}
	}
	return true
}

// description is what describeScript returns for an element.
type description struct {
	Tag       string `json:"tag"`
	Type      string `json:"type"`
	Href      string `json:"href"`
	Field     string `json:"field"`
	Guessed   bool   `json:"guessed"`
	Form      string `json:"form"`
	Query     string `json:"query"`
	Sends     string `json:"sends"`
	Component string `json:"component"`
	Label     string `json:"label"`
	Required  bool   `json:"required"`
	MaxLength int    `json:"maxLength"`
	Selector  string `json:"selector"`
	Popup     string `json:"popup"`
	Message   string `json:"message"`
	Valid     string `json:"validation"`
	Min       string `json:"min"`
	Max       string `json:"max"`
	MinLength int    `json:"minLength"`
	Pattern   string `json:"pattern"`
	// Options are the texts of the options of a select, or of the controls of a radio or checkbox group.
	Options []string `json:"options"`
	Values  []string `json:"values"`
	Accept  string   `json:"accept"`
	// Confirms is set on a link that asks before it goes on.
	Confirms bool `json:"confirms"`
}

// describe completes an accessibility node with its DOM attributes, CSS selector and box.
func describe(ctx context.Context, n axNode) (explore.Element, bool, error) {
	backend := cdpBackend(n.backend)
	obj, err := chromedp.Call(ctx, dom.ResolveNode, dom.ResolveNodeParams{BackendNodeID: backend})
	if err != nil || obj.Object == nil || obj.Object.ObjectID == "" {
		return explore.Element{}, false, nil // the node went away; nothing to record
	}
	defer func() {
		_, _ = chromedp.Call(ctx, runtime.ReleaseObject, runtime.ReleaseObjectParams{ObjectID: obj.Object.ObjectID})
	}()
	byValue := true
	res, err := chromedp.Call(ctx, runtime.CallFunctionOn, runtime.CallFunctionOnParams{
		FunctionDeclaration: describeScript, ObjectID: obj.Object.ObjectID, ReturnByValue: &byValue})
	if err != nil {
		return explore.Element{}, false, fmt.Errorf("chrome: describe element: %w", err)
	}
	if res.ExceptionDetails != nil || res.Result == nil {
		return explore.Element{}, false, nil
	}
	var d description
	if err := json.Unmarshal(res.Result.Value, &d); err != nil {
		return explore.Element{}, false, fmt.Errorf("chrome: decode element: %w", err)
	}
	e := d.element(n.role, n.name)
	if bm, err := chromedp.Call(ctx, dom.GetBoxModel, dom.GetBoxModelParams{BackendNodeID: backend}); err == nil &&
		bm.Model != nil {
		e.Box = boxOf(bm.Model)
	}
	return e, true, nil
}

func (d description) element(role, name string) explore.Element {
	return explore.Element{Role: role, Name: name, Tag: d.Tag, Type: d.Type, Selector: d.Selector, Href: d.Href,
		Field: d.Field, Form: d.Form, Label: d.Label, Required: d.Required, MaxLength: d.MaxLength,
		Popup: d.Popup, Message: d.Message, Validation: d.Valid, Min: d.Min, Max: d.Max, MinLength: d.MinLength,
		Pattern: d.Pattern, Options: d.Options, Values: d.Values, Accept: d.Accept, Query: d.Query, Sends: d.Sends,
		Component: d.Component, Confirms: d.Confirms, Guessed: d.Guessed}
}

// hiddenControls adds the controls that a visible form keeps out of sight and out of the accessibility tree: the text
// area behind a rich text editor, the file input behind a styled button or a collapsed section. The user fills them
// another way, so they are fields of the screen, never filled by the probes.
func hiddenControls(ctx context.Context, p *explore.Page) error {
	found, err := chromedp.Run(ctx, chromedp.Evaluate[[]description](hiddenControlsScript))
	if err != nil {
		return fmt.Errorf("chrome: hidden controls: %w", err)
	}
	for _, d := range found {
		known := slices.ContainsFunc(p.Elements, func(e explore.Element) bool {
			return e.Field == d.Field && e.Form == d.Form
		})
		if d.Field == "" || known {
			continue
		}
		e := d.element("textbox", d.Label)
		e.Hidden = true
		p.Elements = append(p.Elements, e)
	}
	return nil
}

// boxOf returns the border box of a box model in whole CSS pixels.
func boxOf(m *dom.BoxModel) *explore.Box {
	q := m.Border
	if len(q) < 8 {
		return nil
	}
	return &explore.Box{X: int(math.Round(q[0])), Y: int(math.Round(q[1])), Width: int(m.Width),
		Height: int(m.Height)}
}
