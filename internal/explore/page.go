package explore

import (
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/model"
)

// Page is what the browser saw after an action: the final address, the main response, the
// interactive elements, the text, the screenshot and the technical failures.
type Page struct {
	// URL is the final address, after redirects.
	URL string `json:"url"`
	// Status is the HTTP status of the main document; 0 when there was none.
	Status int `json:"status"`
	// Title is the document title.
	Title string `json:"title,omitempty"`
	// Fingerprint is the hash of the structure of the accessibility tree, without data.
	Fingerprint string `json:"fingerprint"`
	// Coarse is the hash of the roles of the structure only, without the names of the controls;
	// empty means the same as Fingerprint.
	Coarse string `json:"coarse,omitempty"`
	// Dialog is true when an open dialog (role dialog or alertdialog) is in the tree.
	Dialog bool `json:"dialog,omitempty"`
	// Confirmed reports a JavaScript dialog, such as confirm(), opened by the action (HU-EXP-04).
	Confirmed bool `json:"confirmed,omitempty"`
	// Elements are the interactive elements, in document order.
	Elements []Element `json:"elements,omitempty"`
	// Lang is the language of the document, from its lang attribute; empty when absent.
	Lang string `json:"lang,omitempty"`
	// Text are the text blocks of the document, hidden ones included. They are data only.
	Text []string `json:"text,omitempty"`
	// HiddenLinks are the links of the document that are not rendered, such as the items of a closed dropdown.
	HiddenLinks []HiddenLink `json:"hidden_links,omitempty"`
	// Screenshot is the PNG capture of the viewport.
	Screenshot []byte `json:"-"`
	// Capture takes the screenshot of a page that looks like one already seen, which has no Screenshot because it is
	// rarely needed. It returns nil once the tab shows another page.
	Capture func() []byte `json:"-"`
	// Requests are the network requests the action produced, in order.
	Requests []Request `json:"requests,omitempty"`
	// Exceptions are the uncaught JavaScript errors.
	Exceptions []string `json:"exceptions,omitempty"`
	// Blank is true when the accessibility tree is empty after the load.
	Blank bool `json:"blank,omitempty"`
	// TimedOut is true when the load exceeded the time limit of the browser.
	TimedOut bool `json:"timedOut,omitempty"`
}

// Element is one interactive element of a page.
type Element struct {
	// Role and Name are the accessible role and name, from the accessibility tree.
	Role string `json:"role"`
	Name string `json:"name"`
	// Tag is the lowercase HTML tag, e.g. "a", "button", "input".
	Tag string `json:"tag"`
	// Type is the type attribute of an input or button.
	Type string `json:"type,omitempty"`
	// Selector is the CSS fallback selector.
	Selector string `json:"selector"`
	// Href is the resolved address of a link.
	Href string `json:"href,omitempty"`
	// Field is the name attribute of a form control.
	Field string `json:"field,omitempty"`
	// Guessed says that the page has no name for the control, and Field comes from its label.
	Guessed bool `json:"-"`
	// Form is the selector of the form the element belongs to, if any.
	Form string `json:"form,omitempty"`
	// Query is, on the submit button of a GET form with an address of its own, that address and the hidden values it
	// sends; empty otherwise. It only serves to compare forms, and is never written.
	Query string `json:"-"`
	// Sends is, on a field of a form that says how it is sent, the method and the address, as "POST http://host/x".
	Sends string `json:"-"`
	// Scripted marks the button that sends its form with a script, since the form has no submit button.
	Scripted bool `json:"-"`
	// Confirms marks a link that asks for a confirmation before it goes on.
	Confirms bool `json:"-"`
	// Component is, on a field, the name of the component of the server that has it, as "products.product-form".
	Component string `json:"-"`
	// Label is the text of the label of a form control.
	Label string `json:"label,omitempty"`
	// Required is the required attribute of a form control.
	Required bool `json:"required,omitempty"`
	// MaxLength is the maxlength attribute; 0 when absent.
	MaxLength int `json:"maxLength,omitempty"`
	// Popup is the aria-haspopup value of the element ("dialog", "menu", "listbox", "true"...), or
	// "dialog" for an element that opens a native dialog; empty when it opens nothing.
	Popup string `json:"popup,omitempty"`
	// Message is the visible error text of a form control: its aria-errormessage or
	// aria-describedby text, or an alert next to it (HU-EXP-03).
	Message string `json:"message,omitempty"`
	// Validation is the browser validation message of a control that is not valid.
	Validation string `json:"validation,omitempty"`
	// Min, Max, MinLength and Pattern are the constraint attributes of a form control.
	Min       string `json:"min,omitempty"`
	Max       string `json:"max,omitempty"`
	MinLength int    `json:"minLength,omitempty"`
	Pattern   string `json:"pattern,omitempty"`
	// Options are the texts of the options of a select, or the labels of the radio buttons or checkboxes that share
	// the name of this one, when they are few.
	Options []string `json:"options,omitempty"`
	// Values are what each of the options sends.
	Values []string `json:"-"`
	// Accept is the accept attribute of a file input.
	Accept string `json:"-"`
	// Hidden marks a control that the page does not render, such as the text area behind a rich text editor.
	Hidden bool `json:"hidden,omitempty"`
	// Box is the position in CSS pixels; nil for an element without layout.
	Box *Box `json:"box,omitempty"`
}

// Box is a rectangle in CSS pixels.
type Box struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Request is one network request.
type Request struct {
	Method string `json:"method"`
	URL    string `json:"url"`
	// Type is the resource type, e.g. "Document", "Script", "XHR".
	Type   string `json:"type"`
	Status int    `json:"status,omitempty"`
	// Failed is true when the request did not complete (network error, blocked).
	Failed bool   `json:"failed,omitempty"`
	Error  string `json:"error,omitempty"`
	// SendsSession is true when a header set by a script carries a session, such as a bearer token. Only the fact is
	// known here: the value never leaves the browser, and the evidence does not have even the fact.
	SendsSession bool `json:"-"`
	// Body is what the request sent, when it can be read; it is never written (sentnames.go).
	Body *Body `json:"-"`
	// Refused are the errors with which the server refused what a script sent, by field; never written (refusal.go).
	Refused *Body `json:"-"`
}

// Fill writes Value into the field found by Selector.
type Fill struct {
	Selector string
	Value    string
	// Choose says that any choice will do, as for a person who only wants to go on: a select takes one of its options
	// when none is Value, a group of radio buttons gets one, a box is ticked and a file input gets a small file.
	Choose bool
}

// isLink reports an element that navigates.
func (e Element) isLink() bool { return e.Href != "" && (e.Tag == "a" || e.Role == "link") }

// isSubmit reports a button that submits its form.
func (e Element) isSubmit() bool {
	if e.Scripted {
		return true
	}
	if e.Tag == "button" {
		return e.Type == "" || e.Type == "submit"
	}
	return e.Tag == "input" && (e.Type == "submit" || e.Type == "image")
}

// isControl reports a form control that takes a value.
func (e Element) isControl() bool {
	switch e.Tag {
	case "select", "textarea":
		return true
	case "input":
		switch e.Type {
		case "submit", "button", "reset", "image", "hidden":
			return false
		}
		return true
	}
	return false
}

// isLoose reports an element that belongs to no <form>.
func (e Element) isLoose() bool { return e.Form == "" }

// isClickable reports an element whose click may open a state of the same page: a dialog, a menu,
// a dropdown or a tab. Links, submit buttons and form controls are excluded: they navigate, send or
// take values, and have their own paths.
//
// A button without a type is a submit button for the browser, so a tab written as <button
// role="tab"> counts by its role; a submit button outside any form submits nothing and counts too.
func (e Element) isClickable() bool {
	if e.isLink() || e.isControl() || e.Selector == "" {
		return false
	}
	switch {
	case e.Popup != "", e.Role == "tab", e.Role == "menuitem":
		return true
	case e.isSubmit():
		return e.Form == "" && e.Tag == "button"
	case e.Tag == "button":
		return e.Type == "button"
	}
	return e.Role == "button" && e.Tag != "input"
}

// stateKind is the kind of the state a click on e leads to, given the page after the click.
func stateKind(e Element, after Page) model.StateKind {
	switch {
	case e.Popup == "dialog" || after.Dialog:
		return model.StateModal
	case e.Role == "tab":
		return model.StateTab
	case e.Popup == "menu" || e.Role == "menuitem":
		return model.StateMenu
	case e.Popup != "":
		return model.StateDropdown
	}
	return model.StatePage
}

// hasPassword reports a page with a password field: a login form.
func (p Page) hasPassword() bool {
	for _, e := range p.Elements {
		if e.Tag == "input" && strings.EqualFold(e.Type, "password") {
			return true
		}
	}
	return false
}

// problems returns the technical failures of the page (CA-EXP-05.1): a 5xx main response, an
// uncaught JavaScript error, a failed request or one answered with 5xx, a blank screen and a
// timeout.
func (p Page) problems() []Problem {
	var out []Problem
	if p.Status >= 500 {
		out = append(out, Problem{Kind: ProblemServerError, Detail: statusText(p.Status)})
	}
	if !p.externalScriptFailed() {
		for _, ex := range p.Exceptions {
			out = append(out, Problem{Kind: ProblemJSError, Detail: ex})
		}
	}
	for _, r := range p.Requests {
		if !failedRequest(r) || isExternal(r.URL) {
			continue
		}
		detail := r.Method + " " + r.URL + ": " + r.Error
		if !r.Failed {
			detail = r.Method + " " + r.URL + ": " + statusText(r.Status)
		}
		out = append(out, Problem{Kind: ProblemFailedRequest, Detail: detail})
	}
	if p.Blank {
		out = append(out, Problem{Kind: ProblemBlank})
	}
	if text := p.failureText(); text != "" {
		out = append(out, Problem{Kind: ProblemServerError, Detail: text})
	}
	if p.TimedOut {
		out = append(out, Problem{Kind: ProblemTimeout})
	}
	return out
}

// failure matches the text of a server that stopped, which PHP and others send with status 200.
var failure = regexp.MustCompile(`(?i)\b(fatal error|parse error|uncaught \w*(error|exception)|sqlstate\[|` +
	`error on this query|sql syntax|(could not|cannot|failed to) connect to (the )?(database|mysql))`)

// maxFailureText bounds the detail of a failure.
const maxFailureText = 200

// failureText returns the text of a page that only says that the server failed, or "". A page with something to do in
// it may talk about errors.
func (p Page) failureText() string {
	if len(p.Elements) > 0 || p.Status >= 400 {
		return ""
	}
	for _, t := range p.Text {
		if failure.MatchString(t) {
			if r := []rune(t); len(r) > maxFailureText {
				t = string(r[:maxFailureText])
			}
			return t
		}
	}
	return ""
}

// HiddenLink is a link of the document that is not rendered: its address and its text.
type HiddenLink struct {
	Href string `json:"href"`
	Text string `json:"text,omitempty"`
	// Selector is the CSS selector of the link, and Opener the one of the element that opens its list, or "".
	Selector string `json:"selector,omitempty"`
	Opener   string `json:"opener,omitempty"`
}
