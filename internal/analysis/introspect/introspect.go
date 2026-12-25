package introspect

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/analysis/adapter"
	"github.com/camtordev/bunji/internal/model"
)

// Exec runs a command in the container of a component of the running system; *execution.System implements it.
type Exec interface {
	Exec(ctx context.Context, component string, env map[string]string, command ...string) (string, error)
}

// Component is a component of the running system with its framework.
type Component struct {
	Name      string
	Framework string
}

// Where the routes of a component come from.
const (
	// OriginIntrospection means the framework listed the routes.
	OriginIntrospection = "introspection"
	// OriginStatic means the routes are the ones of the static analysis.
	OriginStatic = "static"
)

// EvidenceFolder is the folder, inside the evidence folder, of the introspection outputs.
const EvidenceFolder = "introspection"

// ComponentReport says where the routes of one component come from.
type ComponentReport struct {
	Component string `json:"component"`
	Framework string `json:"framework,omitempty"`
	// Origin is OriginIntrospection or OriginStatic.
	Origin string `json:"origin"`
	// Routes is the number of routes the framework listed.
	Routes int `json:"routes"`
	// Error is why the introspection failed (CA-ANA-02.3).
	Error string `json:"error,omitempty"`
}

// Output is an introspection output kept as evidence; Name is relative to the evidence folder.
type Output struct {
	Name string
	Data []byte
}

// Result is what the introspection of the system found.
type Result struct {
	Facts   []analysis.Fact
	Report  []ComponentReport
	Outputs []Output
}

// Route is one route listed by a framework.
type Route struct {
	Method     string   `json:"method"`
	URI        string   `json:"uri"`
	Name       string   `json:"name,omitempty"`
	Action     string   `json:"action"`
	Middleware []string `json:"middleware,omitempty"`
	// Guards are the login and permission checks of the route.
	Guards []string `json:"guards,omitempty"`
	// Forms are the scopes of the fields that the route shows or validates.
	Forms []string `json:"forms,omitempty"`
}

// Parser reads the output of an introspection command.
type Parser func(output string) ([]Route, error)

// parsers are the known parsers by name.
var parsers = map[string]Parser{"laravel-routes": ParseLaravelRoutes, "json-routes": ParseJSONRoutes,
	"gin-routes": ParseGinRoutes}

// Introspector lists the routes of the running components.
type Introspector struct {
	specs  map[string]adapter.Introspection
	exec   Exec
	logger *slog.Logger
}

// New returns an Introspector with the introspection of each framework of the adapters.
func New(list []adapter.Adapter, exec Exec, logger *slog.Logger) *Introspector {
	specs := map[string]adapter.Introspection{}
	for _, a := range list {
		if a.Introspection == nil {
			continue
		}
		for _, fw := range a.Frameworks {
			specs[fw] = *a.Introspection
		}
	}
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Introspector{specs: specs, exec: exec, logger: logger}
}

// Run introspects every component. A failure of one component is only reported; only a cancelled context
// stops it.
func (in *Introspector) Run(ctx context.Context, comps []Component) (Result, error) {
	res := Result{Facts: []analysis.Fact{}, Report: []ComponentReport{}}
	sorted := append([]Component(nil), comps...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Name < sorted[j].Name })
	for _, c := range sorted {
		if err := ctx.Err(); err != nil {
			return res, fmt.Errorf("introspect: %w", err)
		}
		rep, facts, out := in.one(ctx, c)
		res.Report = append(res.Report, rep)
		res.Facts = append(res.Facts, facts...)
		res.Outputs = append(res.Outputs, out...)
	}
	return res, nil
}

func (in *Introspector) one(ctx context.Context, c Component) (ComponentReport, []analysis.Fact, []Output) {
	rep := ComponentReport{Component: c.Name, Framework: c.Framework, Origin: OriginStatic}
	spec, ok := in.specs[c.Framework]
	if !ok {
		return rep, nil, nil
	}
	parse, ok := parsers[spec.Parser]
	if !ok || len(spec.Command) == 0 {
		rep.Error = fmt.Sprintf("introspection of %s is not supported (parser %q)", c.Framework, spec.Parser)
		in.logger.WarnContext(ctx, "introspection not supported", "component", c.Name, "parser", spec.Parser)
		return rep, nil, nil
	}
	text, err := in.run(ctx, c.Name, spec)
	var routes []Route
	if err == nil {
		routes, err = parse(text)
	}
	if err != nil {
		rep.Error = err.Error()
		in.logger.WarnContext(ctx, "introspection failed, keeping the static routes", "component", c.Name,
			"error", err)
		return rep, nil, nil
	}
	out := evidenceOf(c.Name, routes)
	rep.Origin, rep.Routes = OriginIntrospection, len(routes)
	in.logger.InfoContext(ctx, "routes introspected", "component", c.Name, "routes", len(routes))
	facts, outs := routeFacts(routes, out), []Output{out}
	declared, more, err := in.fields(text, c.Name)
	if err != nil { // the routes are still true
		rep.Error = err.Error()
		in.logger.WarnContext(ctx, "fields of the code not read", "component", c.Name, "error", err)
	}
	return rep, append(facts, declared...), append(outs, more...)
}

// run returns the output of the command of spec in a component or, when it fails, the one for the older versions.
func (in *Introspector) run(ctx context.Context, component string, spec adapter.Introspection) (string, error) {
	text, err := in.exec.Exec(ctx, component, nil, spec.Command...)
	if err == nil || len(spec.OldCommand) == 0 {
		return text, err
	}
	in.logger.InfoContext(ctx, "listing the routes as in an older version", "component", component, "error", err)
	if old, oldErr := in.exec.Exec(ctx, component, nil, spec.OldCommand...); oldErr == nil {
		return old, nil
	}
	return text, err
}

// fields reads the fields that the script of a component printed beside its routes.
func (in *Introspector) fields(text, component string) ([]analysis.Fact, []Output, error) {
	fields, err := ParseFields(text)
	if err != nil || len(fields) == 0 {
		return nil, nil, err
	}
	out, err := fieldsOutput(component, fields)
	if err != nil {
		return nil, nil, err
	}
	return fieldFacts(fields, out), []Output{out}, nil
}

// evidenceOf writes the routes one per line, so each fact points to the line of its route.
func evidenceOf(component string, routes []Route) Output {
	var b strings.Builder
	b.WriteString("[\n")
	for i, r := range routes {
		b.WriteString("  " + routeJSON(r))
		if i < len(routes)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("]\n")
	return Output{Name: EvidenceFolder + "/" + component + "-routes.json", Data: []byte(b.String())}
}

// routeFacts turns the routes into facts with origin introspection; the route on index i is on line i+2.
func routeFacts(routes []Route, out Output) []analysis.Fact {
	sum := sha256.Sum256(out.Data)
	hash := "sha256:" + hex.EncodeToString(sum[:])
	var facts []analysis.Fact
	for i, r := range routes {
		ev := []model.Evidence{{Kind: model.EvidenceIntrospection, Ref: out.Name + ":" + strconv.Itoa(i+2),
			Hash: hash, Excerpt: excerpt(routeJSON(r))}}
		subject := "route:" + r.Method + " " + r.URI
		add := func(predicate, value string) {
			facts = append(facts, analysis.Fact{Subject: subject, Predicate: predicate, Value: value,
				Origin: model.OriginIntrospection, Evidence: ev})
		}
		add("route", r.Action)
		if r.Name != "" {
			add("route.name", r.Name)
		}
		if len(r.Middleware) > 0 {
			add("route.middlewares", strings.Join(r.Middleware, ","))
		}
		for _, g := range r.Guards {
			add("route.middleware", g)
		}
		for _, f := range r.Forms {
			add(analysis.PredicateRouteForm, scopeName(f))
		}
	}
	return facts
}

func excerpt(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// routeJSON is the route as one line of JSON.
func routeJSON(r Route) string {
	data, err := json.Marshal(r)
	if err != nil {
		return r.Method + " " + r.URI
	}
	return string(data)
}
