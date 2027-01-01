package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/live"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pipeline"
)

// The stage that sends the forms of the copy and its file.
const (
	formStageName = "forms"
	formsFile     = "observed.json"
	// formsTime is how long it can take: what was learnt until then is kept.
	formsTime = 8 * time.Minute
	// probeGood is the kind of the submission with good values.
	probeGood = "valid"
)

func formsArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: formStageName, Name: formsFile, FormatVersion: 1}
}

// observedForm is what the forms of one screen answered.
type observedForm struct {
	Rules   map[string][]live.Rule `json:"rules,omitempty"` // Rules are the ones of each field.
	Refuses []string               `json:"refuses,omitempty"`
}

// formStage sends the forms of the system that Bunji started, empty, with wrong values, with good ones and with the
// same again, to see what it checks and what it says. It writes data, so it only exists for the copy of the sandbox and
// never for the system of the dev. The run goes on without it: the brain has what was read and seen.
type formStage struct{ inner *explore.Stage }

var _ pipeline.Stage = formStage{}

func newFormStage(opts explore.StageOptions, limit time.Duration) formStage {
	opts.Regen, opts.RouteFacts = false, nil
	opts.Limits.Timeout = formsTime
	if limit > 0 {
		opts.Limits.Timeout = min(limit, formsTime)
	}
	opts.Forms, opts.FormsInputs = screensWithForm, []pipeline.ArtifactRef{lookArtifact()}
	return formStage{inner: explore.NewStage(opts)}
}

func (formStage) Name() string                     { return formStageName }
func (s formStage) Inputs() []pipeline.ArtifactRef { return s.inner.Inputs() }
func (formStage) Outputs() []pipeline.ArtifactRef  { return []pipeline.ArtifactRef{formsArtifact()} }

// Run writes forms/observed.json, by the path of each screen.
func (s formStage) Run(ctx context.Context, env pipeline.StageEnv) error {
	out := map[string]observedForm{}
	err := s.inner.Run(ctx, env)
	if ctx.Err() != nil {
		return fmt.Errorf("cli: forms: %w", err)
	}
	if err != nil {
		env.Logger.WarnContext(ctx, "the forms were not all sent", "error", err)
	}
	if err == nil || errors.Is(err, llm.ErrBudgetExceeded) {
		if out, err = observedIn(env); err != nil {
			env.Logger.WarnContext(ctx, "what the forms answered could not be read", "error", err)
			out = map[string]observedForm{}
		}
	}
	rules := 0
	for _, f := range out {
		for _, r := range f.Rules {
			rules += len(r)
		}
	}
	env.Logger.InfoContext(ctx, "forms sent", "screens", len(out), "rules", rules)
	data, err := json.Marshal(out)
	if err != nil {
		return fmt.Errorf("cli: forms: %w", err)
	}
	if err := os.WriteFile(env.OutputPath(formsFile), data, 0o600); err != nil {
		return fmt.Errorf("cli: forms: write: %w", err)
	}
	return nil
}

// screensWithForm are the screens of the visit where somebody writes something, with an address of each.
func screensWithForm(env pipeline.StageEnv) (patterns, addresses []string, err error) {
	var l look
	if err := readJSONFile(env.InputPath(lookArtifact()), &l); err != nil {
		return nil, nil, err
	}
	if l.App == nil {
		return nil, nil, nil
	}
	for _, p := range slices.Sorted(maps.Keys(l.App.Pages)) {
		sends := slices.ContainsFunc(l.App.Pages[p].Elements, func(e live.Element) bool {
			return len(e.Fills) > 0 || e.Submits != "" && !strings.HasPrefix(e.Submits, "GET ")
		})
		address := p
		if strings.Contains(p, "{") {
			address = l.App.Samples[p]
		}
		if sends && address != "" {
			patterns, addresses = append(patterns, p), append(addresses, address)
		}
	}
	return patterns, addresses, nil
}

// observedIn reads what the exploration of the forms left in the folder of the stage.
func observedIn(env pipeline.StageEnv) (map[string]observedForm, error) {
	var in model.Input
	if err := readJSONFile(env.OutputPath(explore.InputFile), &in); err != nil {
		return nil, err
	}
	var rep explore.Report
	if err := readJSONFile(env.OutputPath(explore.ReportFile), &rep); err != nil {
		return nil, err
	}
	out := rulesOfFields(in)
	for _, p := range rep.Probes {
		form := out[p.Route]
		for _, t := range refusalOf(p, rep.Probes) {
			if !slices.Contains(form.Refuses, t) {
				form.Refuses = append(form.Refuses, t)
			}
		}
		if form.Rules == nil {
			form.Rules = map[string][]live.Rule{}
		}
		for _, m := range p.Messages {
			r := live.Rule{Type: string(model.RuleCustom), Message: m.Text}
			if !explains(form.Rules[m.Field], m.Text) {
				form.Rules[m.Field] = append(form.Rules[m.Field], r)
			}
		}
		if len(form.Refuses)+len(form.Rules) > 0 {
			out[p.Route] = form
		}
	}
	return out, nil
}

// explains reports whether a rule already has the message of a field. One that has none is still a check that the user
// meets, such as "This room is already booked for the selected dates". The numbers do not count: "it has 11" and "it
// has 256" are the same message.
func explains(rules []live.Rule, text string) bool {
	plain := func(s string) string { return anyNumber.ReplaceAllString(s, "0") }
	return slices.ContainsFunc(rules, func(r live.Rule) bool { return plain(r.Message) == plain(text) })
}

var anyNumber = regexp.MustCompile(`\d+`)

// refusalOf returns what a submission said when it was not taken. Nobody says which answer is a success, so it is
// compared with the one of the good values: a submission that ends in the page where the good one went,
// or that had no error when the good one did, was taken; and what
// the good one also says, prove no refusal.
func refusalOf(p explore.ProbeRecord, all []explore.ProbeRecord) []string {
	if p.Kind == probeGood {
		return nil
	}
	for _, good := range all {
		if good.Kind != probeGood || good.Role != p.Role || good.Route != p.Route || good.Form != p.Form {
			continue
		}
		if p.Accepted && (!good.Accepted || good.Landed != p.Route && p.Landed == good.Landed) {
			return nil
		}
		return slices.DeleteFunc(slices.Clone(p.Says), func(t string) bool { return slices.Contains(good.Says, t) })
	}
	return p.Says
}

// rulesOfFields joins the rules that the submissions proved with their messages, by the route of the screen.
func rulesOfFields(in model.Input) map[string]observedForm {
	routes, messages := map[string]string{}, map[string]string{}
	for _, s := range in.Entities.Screens {
		routes[s.ID] = s.Route
	}
	fields := map[string]model.Field{}
	for _, f := range in.Entities.Fields {
		fields[f.ID] = f
	}
	for _, c := range in.Claims {
		if kind, ok := strings.CutPrefix(c.Predicate, "message:"); ok {
			kind, _, _ = strings.Cut(kind, ":")
			messages[c.Subject+" "+kind] = c.Value
		}
	}
	out := map[string]observedForm{}
	for _, c := range in.Claims {
		kind, ok := strings.CutPrefix(c.Predicate, "rule:")
		f := fields[c.Subject]
		route := routes[f.Screen]
		r, known := ruleOf(kind, c.Value, messages[c.Subject+" "+kind])
		if !ok || !known || route == "" || slices.Contains(out[route].Rules[f.Name], r) {
			continue
		}
		if out[route].Rules == nil {
			out[route] = observedForm{Rules: map[string][]live.Rule{}}
		}
		out[route].Rules[f.Name] = append(out[route].Rules[f.Name], r)
	}
	return out
}

// ruleOf is a rule of the exploration in the words of the brain; one that needs a value and has none says nothing.
func ruleOf(kind, value, message string) (live.Rule, bool) {
	r := live.Rule{Type: kind, Value: value, Message: message}
	switch model.RuleKind(kind) {
	case model.RuleEnum:
		r.Type = "in"
	case model.RuleCustom:
		if other, ok := strings.CutPrefix(value, "equalTo:"); ok {
			r.Type, r.Value = "equalTo", other
		} else {
			return r, false // the type of the field already says it
		}
	case model.RuleMin, model.RuleMax, model.RuleMinLength, model.RuleMaxLength:
		if value == "" {
			return r, false
		}
	}
	return r, true
}

// observe puts what the forms answered in the screens that were seen.
func observe(app *live.Result, forms map[string]observedForm, fixed func(string) bool) {
	shapes := map[string]*live.Page{}
	for p, page := range app.Pages {
		shapes[routeParam.ReplaceAllString(p, "{}")] = page
	}
	for route, form := range forms {
		page := shapes[routeParam.ReplaceAllString(route, "{}")]
		if page == nil {
			continue
		}
		for i := range page.Fields {
			page.Fields[i].Observed = form.Rules[page.Fields[i].Name]
		}
		for _, t := range form.Refuses {
			if fixed(t) { // a text that the code does not have may be data
				page.Refuses = append(page.Refuses, t)
			}
		}
	}
}
