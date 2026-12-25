package jscheck

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	ts "github.com/tree-sitter/go-tree-sitter"
)

// refusal says how sure it is that a branch refuses the form.
type refusal int

const (
	accepted refusal = iota
	// answered is a branch that only answers: it may be the end of a form that is right.
	answered
	// returned goes back to the same page.
	returned
	// refused says an error.
	refused
)

var (
	// failureName matches errors, name_err and emailErr, but not referrer or override.
	failureName = regexp.MustCompile(`(?i:error|invalid|warn|fail|danger|err(?:s|msg|_|\d|\W|$))|` +
		`(?:^|[^A-Za-z])err|Err`)
	successName = regexp.MustCompile(`(?i)success|\bok\b`)
	validName   = regexp.MustCompile(`(?i:valid|success)|(?:^|[^A-Za-z])(?i:ok)$|[a-z]O[kK]$`)
	invalidName = regexp.MustCompile(`(?i)invalid|unsuccess`)
	messageName = regexp.MustCompile(`(?i)^(m(e)?ss?a?ge?|info|alert|notice|text|title|detail|reason|flash)s?$`)
	failureText = regexp.MustCompile(`(?i)\b(errors?|invalid|required|must|already|exists?|taken|in use|incorrect|` +
		`wrong|missing|fail(ed|ure)?|not (match|valid|allowed|be)|n['’]?t match|at least|too (short|long)|empty|` +
		`please (enter|fill|provide|choose|type))\b`)
	failureCode = regexp.MustCompile(`(?i)BAD_?REQUEST|CONFLICT|UNPROCESSABLE|UNAUTHORIZED|FORBIDDEN|NOT_?FOUND`)
)

// refuses says whether the statements of a branch, without the ones inside others, refuse the form.
func (r *reader) refuses(f *frame, branch []*ts.Node) refusal {
	most, success, others := accepted, false, 0
	for _, s := range branch {
		e := bare(expression(s))
		if e == nil {
			if s.Kind() != "return_statement" {
				others++
			}
			continue
		}
		if s.Kind() == "throw_statement" {
			if caught(s) {
				most = refused
			}
			continue
		}
		if on, _ := f.mod.callee(e); on != nil && f.mod.text(on) == "console" {
			continue
		}
		others++
		most = max(most, r.refusal(f, e))
		success = success || e.Kind() == "call_expression" && r.succeeds(f, e)
	}
	if most < refused && (others > 1 || success) {
		return accepted
	}
	return most
}

// expression returns the expression of a statement that has only one.
func expression(s *ts.Node) *ts.Node {
	switch s.Kind() {
	case "expression_statement", "return_statement", "throw_statement":
		return first(named(s))
	}
	return nil
}

// caught reports whether an error thrown at a node gets to the user: nothing catches it, or what does refuses the form.
func caught(at *ts.Node) bool {
	for p := at.Parent(); p != nil && !isFunction(p); p = p.Parent() {
		if p.Kind() != "try_statement" {
			continue
		}
		handler, tried := p.ChildByFieldName("handler"), p.ChildByFieldName("body")
		if handler == nil || at.StartByte() >= tried.EndByte() {
			continue
		}
		answers := false
		walk(handler.ChildByFieldName("body"), func(c *ts.Node) {
			answers = answers || c.Kind() == "throw_statement" || c.Kind() == "call_expression" && len(args(c)) > 0
		})
		return answers
	}
	return true
}

// refusal says whether one expression refuses the form.
func (r *reader) refusal(f *frame, e *ts.Node) refusal {
	switch e.Kind() {
	case "assignment_expression":
		target, right := e.ChildByFieldName("left"), e.ChildByFieldName("right")
		left := f.mod.text(target)
		if !r.counts(f, target) {
			return accepted
		}
		if f.keepsErrors(left) && !f.mod.nothing(right) && bare(right).Kind() != "object" ||
			saysValid(left) && bare(right).Kind() == "false" {
			return refused
		}
	case "call_expression":
		if on, name := f.mod.callee(e); name == "reject" && on != nil && f.mod.text(on) == "Promise" {
			return refused
		}
		return r.refusalCall(f, e)
	}
	return accepted
}

// saysValid reports whether a name says that the form is right, so that it refuses it when it is false.
func saysValid(name string) bool {
	return validName.MatchString(name) && !invalidName.MatchString(name)
}

// keepsErrors reports whether a variable, or a member of it, is where a function keeps the errors.
func (f *frame) keepsErrors(target string) bool {
	return failureName.MatchString(target) || f.notes != "" && memberOf.FindString(target) == f.notes
}

func (r *reader) refusalCall(f *frame, e *ts.Node) refusal {
	on, name := f.mod.callee(e)
	given := args(e)
	if on == nil {
		switch r.value(f, e.ChildByFieldName("function"), 0).kind {
		case next:
			a := first(given)
			said, _ := f.mod.literal(a)
			return sure(a != nil && !f.mod.nothing(a) && said != "route")
		case done:
			return r.done(f, given)
		}
		return r.helped(f, given)
	}
	switch {
	case (name == "push" || name == "unshift") && f.keepsErrors(f.mod.text(on)):
		return sure(r.counts(f, on))
	case name == "flash" && r.value(f, on, 0).kind == request:
		return sure(len(given) == 2 && !r.succeeds(f, e) && (failureName.MatchString(f.mod.text(given[0])) ||
			r.complains(f, given[1], true)))
	case r.root(f, e) == response:
		return r.answer(f, e)
	}
	return r.helped(f, given)
}

func sure(yes bool) refusal {
	if yes {
		return refused
	}
	return accepted
}

// helped reads a call to a function that gets the request or the response, and an object with the error.
func (r *reader) helped(f *frame, given []*ts.Node) refusal {
	web, complaint := false, false
	for _, a := range given {
		k := r.value(f, a, 0).kind
		web = web || k == request || k == response
		complaint = complaint || k == object && r.complains(f, a, false)
	}
	return sure(web && complaint)
}

// root returns what a chain of calls starts with: the response for res.status(400).json({}).
func (r *reader) root(f *frame, e *ts.Node) kind {
	for e != nil && e.Kind() == "call_expression" {
		on, _ := f.mod.callee(e)
		if on == nil {
			return unknown
		}
		e = on
	}
	return r.value(f, e, 0).kind
}

// answer reads what a handler answers.
func (r *reader) answer(f *frame, e *ts.Node) refusal {
	status := r.status(f, e)
	if status >= 400 {
		return refused
	}
	_, name := f.mod.callee(e)
	given := args(e)
	for i, a := range given {
		if (i > 0 || name != "render") && r.complains(f, a, name != "redirect" && name != "render") {
			return refused
		}
	}
	switch {
	case status > 0:
		return accepted
	case name == "redirect" && r.same(f, given):
		return returned
	case slices.Contains([]string{"redirect", "render", "send", "json"}, name):
		return answered
	}
	return accepted
}

// status returns the code of a chain of calls on the response, or 0.
func (r *reader) status(f *frame, e *ts.Node) int {
	status := 0
	for c := e; c != nil && c.Kind() == "call_expression"; {
		on, name := f.mod.callee(c)
		if name == "status" || name == "sendStatus" || name == "code" {
			if code, ok := r.space.number(f.mod, first(args(c))); ok {
				status = code
			} else if failureCode.MatchString(f.mod.text(first(args(c)))) {
				status = 400
			}
		}
		c = on
	}
	return status
}

// same reports whether a redirect goes back to the page of the form.
func (r *reader) same(f *frame, given []*ts.Node) bool {
	if len(given) == 0 {
		return false
	}
	to, ok := f.mod.literal(given[len(given)-1])
	if !ok {
		return regexp.MustCompile(`(?i)originalUrl|referr?er`).MatchString(f.mod.text(given[len(given)-1]))
	}
	return to == "back" || strings.Trim(r.uri, "/") != "" && strings.HasSuffix(strings.TrimRight(to, "/"),
		strings.TrimRight(r.uri, "/"))
}

// complains reports whether an argument says an error: an object with it, or a text when it is allowed.
func (r *reader) complains(f *frame, n *ts.Node, text bool) bool {
	e := entity{f.mod, bare(n)}
	if e.node != nil && e.node.Kind() == "identifier" {
		e = r.space.eval(e, 0)
	}
	if !e.known() || e.node == nil {
		return false
	}
	switch e.node.Kind() {
	case "string", "template_string":
		return text && failureText.MatchString(e.mod.text(e.node))
	case "object":
		all, _ := e.mod.members(e.node)
		return slices.ContainsFunc(all, e.mod.failure)
	}
	return false
}

// failure reports whether a property of an object says an error.
func (m *module) failure(p member) bool {
	v := bare(p.value)
	said, _ := m.literal(v)
	switch {
	case m.nothing(v):
		return saysValid(p.name) && v.Kind() == "false"
	case failureName.MatchString(p.name):
		return true
	case p.name == "status" || p.name == "result" || p.name == "type":
		return failureName.MatchString(said)
	}
	return messageName.MatchString(p.name) && failureText.MatchString(said)
}

// succeeds reports whether a call says that all went well.
func (r *reader) succeeds(f *frame, e *ts.Node) bool {
	_, name := f.mod.callee(e)
	a := first(args(e))
	if a == nil {
		return false
	}
	said, ok := f.mod.literal(a)
	if name == "flash" {
		return ok && successName.MatchString(said)
	}
	if name != "json" && name != "send" {
		return false
	}
	if ok {
		return successName.MatchString(said)
	}
	all, _ := f.mod.members(a)
	return slices.ContainsFunc(all, func(m member) bool {
		said, _ := f.mod.literal(bare(m.value))
		return successName.MatchString(m.name) && bare(m.value).Kind() == "true" || m.name == "status" &&
			successName.MatchString(said)
	})
}

// digits is the text of a limit.
func digits(n int) string { return strconv.Itoa(n) }
