package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"sync"
	"time"
)

// ErrModelOff reports that the model gave no valid answer twice in a row in a stage, and is not asked again there:
// Bunji goes on by itself. It is also an ErrInvalidOutput, so the callers that go on without an answer go on.
var ErrModelOff = fmt.Errorf("%w: the model is off for this stage", ErrInvalidOutput)

// maxInvalid is how many answers in a row that are not valid turn the model off for a stage.
const maxInvalid = 2

// maxShortChars bounds the text of a short question (TierFast), about 2000 tokens: a small model reads it slowly and
// loses what comes at the end. The callers put the cause first.
const maxShortChars = 8000

// exampleValue matches a placeholder of an example in the instructions, as "search":"<text to find>", that a small
// model copies as it is instead of writing its own value.
var exampleValue = regexp.MustCompile(`"\w+"\s*:\s*"(<[^"<>]+>|\.\.\.)"`)

// maxLocalTime is how long a model of the own machine may work for one stage: it writes some words each second, and a
// project has hundreds of questions that Bunji can also answer by itself.
const maxLocalTime = 5 * time.Minute

// Guard is a Gateway that refuses an answer that copies an example of the instructions, and turns the model off for a
// stage after maxInvalid answers in a row that are not valid. With a model of the own machine (Local) it also shortens
// the short questions and bounds the time of each stage.
type Guard struct {
	next   Gateway
	logger *slog.Logger
	clock  Clock // set for a model of the own machine
	mu     sync.Mutex
	failed map[string]int
	spent  map[string]time.Duration
}

// NewGuard returns the Guard around next.
func NewGuard(next Gateway, logger *slog.Logger) *Guard {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Guard{next: next, logger: logger, failed: map[string]int{}, spent: map[string]time.Duration{}}
}

// Local sets the limits of a model of the own machine, whose time clock measures. A failure of its server counts as an
// answer that is not valid. It returns g.
func (g *Guard) Local(clock Clock) *Guard {
	g.clock = clock
	return g
}

// Complete implements Gateway.
func (g *Guard) Complete(ctx context.Context, req Request) (Response, error) {
	if g.off(req.Stage) {
		return Response{}, ErrModelOff
	}
	if g.clock != nil && req.Tier == TierFast {
		req.Messages = shortened(req.Messages)
	}
	resp, err := g.timed(ctx, req)
	if err == nil && copiesExample(req.System, resp.JSON) {
		err = fmt.Errorf("%w: the answer copies an example of the instructions", ErrInvalidOutput)
	}
	g.count(ctx, req.Stage, err)
	if err != nil {
		return Response{}, err
	}
	return resp, nil
}

// timed asks the model and, when it is of the own machine, adds the time to the one of the stage.
func (g *Guard) timed(ctx context.Context, req Request) (Response, error) {
	if g.clock == nil {
		return g.next.Complete(ctx, req)
	}
	start := g.clock.Now()
	resp, err := g.next.Complete(ctx, req)
	g.mu.Lock()
	defer g.mu.Unlock()
	before := g.spent[req.Stage]
	g.spent[req.Stage] = before + g.clock.Now().Sub(start)
	if before < maxLocalTime && g.spent[req.Stage] >= maxLocalTime {
		g.logger.InfoContext(ctx, "the model of this machine used its time for the stage: Bunji goes on by itself",
			"stage", req.Stage, "time", g.spent[req.Stage].String())
	}
	return resp, err
}

func (g *Guard) off(stage string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.failed[stage] >= maxInvalid || g.spent[stage] >= maxLocalTime
}

func (g *Guard) count(ctx context.Context, stage string, err error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	broken := g.clock != nil && err != nil && ctx.Err() == nil // its server does not answer
	if !errors.Is(err, ErrInvalidOutput) && !broken {
		g.failed[stage] = 0
		return
	}
	g.failed[stage]++
	if g.failed[stage] == maxInvalid {
		g.logger.WarnContext(ctx, "the model gave no valid answer twice in a row: Bunji goes on by itself",
			"stage", stage)
	}
}

// shortened cuts the last message so the whole question stays under maxShortChars; the beginning is kept.
func shortened(msgs []Message) []Message {
	total := 0
	for _, m := range msgs {
		total += len(m.Content)
	}
	if total <= maxShortChars || len(msgs) == 0 {
		return msgs
	}
	out := slices.Clone(msgs)
	last := &out[len(out)-1]
	keep := max(len(last.Content)-(total-maxShortChars), 0)
	last.Content = validUTF8Prefix(last.Content, keep) + "\n[...]"
	return out
}

func validUTF8Prefix(s string, n int) string {
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}

// copiesExample reports whether a text value of the answer is one of the examples of the instructions.
func copiesExample(system string, answer json.RawMessage) bool {
	if len(answer) == 0 {
		return false
	}
	var examples []string
	for _, m := range exampleValue.FindAllStringSubmatch(system, -1) {
		examples = append(examples, m[1])
	}
	if len(examples) == 0 {
		return false
	}
	var v any
	if json.Unmarshal(answer, &v) != nil {
		return false
	}
	return anyText(v, func(s string) bool { return slices.Contains(examples, s) })
}

func anyText(v any, match func(string) bool) bool {
	switch x := v.(type) {
	case string:
		return match(x)
	case []any:
		return slices.ContainsFunc(x, func(e any) bool { return anyText(e, match) })
	case map[string]any:
		for _, e := range x {
			if anyText(e, match) {
				return true
			}
		}
	}
	return false
}
