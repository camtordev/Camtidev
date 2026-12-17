package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/model"
)

// errTooManyTools reports an LLM that kept calling tools past the limit.
var errTooManyTools = errors.New("agent: too many tool calls")

// Ask implements Agent. The LLM may call read-only tools up to Config.MaxToolRounds times; the
// final output is verified against the model before it is emitted.
func (a *Guide) Ask(ctx context.Context, q Question, emit Emit) error {
	a = a.forQuestion(q)
	if a.asksHidden(q.Text) {
		ans := &Answer{Kind: KindHidden, Text: a.t("agent.hidden")}
		a.remember(q, ans)
		emit(Event{Type: EventAnswer, Answer: ans})
		return nil
	}
	req, err := a.Request(q)
	if err != nil {
		emit(Event{Type: EventError, Message: a.t("agent.error.empty")})
		return err
	}
	emit(Event{Type: EventStatus, Message: a.t("agent.status.thinking")})
	out, err := a.converse(ctx, q, req)
	if errors.Is(err, errTooManyTools) {
		a.deps.Logger.WarnContext(ctx, "agent abstains", "reason", err)
		emit(Event{Type: EventAnswer, Answer: a.abstain()})
		return nil
	}
	if err != nil {
		emit(Event{Type: EventError, Message: a.t("agent.error.failed")})
		return fmt.Errorf("agent: ask: %w", err)
	}
	ans := a.answer(ctx, q, out)
	a.keepGuide(q, ans)
	a.remember(q, ans)
	emit(Event{Type: EventAnswer, Answer: ans})
	return nil
}

// converse runs the tool loop and returns the first output that is not a tool call.
func (a *Guide) converse(ctx context.Context, q Question, req llm.Request) (output, error) {
	for round := 0; ; round++ {
		resp, err := a.deps.Gateway.Complete(ctx, req)
		if err != nil {
			return output{}, err
		}
		var out output
		if err := json.Unmarshal(resp.JSON, &out); err != nil {
			return output{}, fmt.Errorf("agent: decode output: %w", err)
		}
		if out.Kind != "tool" {
			return out, nil
		}
		if out.Tool == nil || round >= a.cfg.MaxToolRounds {
			return output{}, errTooManyTools
		}
		result, err := a.runTool(q, *out.Tool)
		if err != nil {
			return output{}, err
		}
		req.Messages = append(req.Messages, llm.Message{Role: llm.RoleAssistant, Content: string(resp.JSON)},
			toolMessage(result))
	}
}

// answer turns a final output into the answer shown to the client. An output that fails the
// verification is replaced as a whole by an abstention (CA-AGE-04.1).
func (a *Guide) answer(ctx context.Context, q Question, out output) *Answer {
	switch Kind(out.Kind) {
	case KindRefuse:
		return &Answer{Kind: KindRefuse, Text: a.t("agent.refuse")}
	case KindOutOfScope:
		return &Answer{Kind: KindOutOfScope, Text: a.t("agent.out_of_scope")}
	case KindExplain, KindGuide:
	default:
		return a.abstain()
	}
	refs, ok := a.verify(out)
	if !ok {
		a.deps.Logger.WarnContext(ctx, "agent abstains", "reason", "claim without a valid reference")
		return a.abstain()
	}
	ans := &Answer{Kind: Kind(out.Kind), Text: claimsText(out.Claims), Refs: refs}
	if ans.Kind == KindGuide {
		ans = a.guide(q, out.Target, ans)
	}
	return a.withNotices(ans)
}

// verify checks that there is at least one claim, that every claim has references and that every
// reference, and the target of a guide, is a visible entity of the model.
func (a *Guide) verify(out output) ([]string, bool) {
	if len(out.Claims) == 0 {
		return nil, false
	}
	var refs []string
	for _, c := range out.Claims {
		if strings.TrimSpace(c.Text) == "" || len(c.Refs) == 0 {
			return nil, false
		}
		for _, r := range c.Refs {
			if !a.graph.ids[r] {
				return nil, false
			}
			refs = appendUnique(refs, r)
		}
	}
	if Kind(out.Kind) == KindGuide && !a.graph.ids[out.Target] {
		return nil, false
	}
	return refs, true
}

// guide adds the steps of the shortest path to the target, or replaces the answer when there is
// no path from the current page.
func (a *Guide) guide(q Question, target string, ans *Answer) *Answer {
	steps, err := a.route(q.Path, target)
	switch {
	case errors.Is(err, errNoCurrent):
		return &Answer{Kind: KindNoRoute, Text: a.t("agent.guide.no_current")}
	case err != nil:
		return &Answer{Kind: KindNoRoute, Text: a.t("agent.guide.no_route")}
	case len(steps) == 0:
		ans.Kind = KindExplain
		ans.Text = strings.TrimSpace(ans.Text + "\n\n" + a.t("agent.guide.here"))
		return ans
	}
	for _, s := range steps {
		ans.Steps = append(ans.Steps, a.step(s))
	}
	ans.target = target
	return ans
}

func (a *Guide) step(s model.Step) Step {
	st := a.graph.states[s.From]
	scr := a.graph.screens[st.Screen]
	locs, _ := a.graph.query.ElementLocators(s.Element)
	return Step{Element: s.Element, Name: s.ElementName, Text: a.t("agent.step."+string(s.ActionKind), s.ElementName),
		Screen: scr.ID, Route: scr.Route, Locators: locs}
}

func (a *Guide) abstain() *Answer {
	return &Answer{Kind: KindUnknown, Text: a.t("agent.unknown")}
}

func (a *Guide) t(key string, args ...any) string {
	return a.deps.Translator.T(a.cfg.Lang, key, args...)
}

func claimsText(claims []claim) string {
	parts := make([]string, 0, len(claims))
	for _, c := range claims {
		parts = append(parts, strings.TrimSpace(c.Text))
	}
	return strings.Join(parts, "\n\n")
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}
