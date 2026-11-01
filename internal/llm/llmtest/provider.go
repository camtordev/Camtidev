package llmtest

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/camtordev/camtidev/internal/llm"
)

// DefaultName is the provider name used when NewProvider gets an empty one.
const DefaultName = "fake"

// Errors of the fake provider.
var (
	// ErrUnknownPrompt makes a test fail explicitly when a prompt has no recorded reply (CA-LLM-05.3).
	ErrUnknownPrompt = errors.New("llmtest: no recorded response for prompt")
	// ErrNoClock reports a delayed reply on a provider built without a clock.
	ErrNoClock = errors.New("llmtest: delayed reply needs a clock")
	// ErrNoReplies reports a recording without replies.
	ErrNoReplies = errors.New("llmtest: recording without replies")
)

// invalidJSON is the text answered by InvalidJSON.
const invalidJSON = `{"truncated": `

// Reply is one recorded answer or failure.
type Reply struct {
	// Text is the answer text.
	Text string
	// Model is the model reported in the answer; empty keeps the requested model.
	Model string
	// Usage is the token count reported in the answer.
	Usage llm.Usage
	// Status, when non-zero, answers *llm.StatusError with this HTTP code instead.
	Status int
	// Err, when non-nil, is returned instead of an answer.
	Err error
	// Delay waits on the clock before answering; the call ends early if its context is done.
	Delay time.Duration
}

// Text returns a reply with the given text.
func Text(s string) Reply { return Reply{Text: s} }

// InvalidJSON returns a reply whose text is not valid JSON.
func InvalidJSON() Reply { return Reply{Text: invalidJSON} }

// Status returns a reply that fails with the given HTTP status code.
func Status(code int) Reply { return Reply{Status: code} }

// Fail returns a reply that fails with err.
func Fail(err error) Reply { return Reply{Err: err} }

// WithUsage returns a copy of r reporting the given token counts.
func (r Reply) WithUsage(in, out int64) Reply {
	r.Usage = llm.Usage{InputTokens: in, OutputTokens: out}
	return r
}

// WithDelay returns a copy of r answered after d on the provider clock.
func (r Reply) WithDelay(d time.Duration) Reply {
	r.Delay = d
	return r
}

// Provider is a deterministic llm.Provider. Replies are recorded per prompt and consumed in order;
// the last one repeats forever, so a repeated prompt always gets the same answer (CA-LLM-05.1).
type Provider struct {
	name  string
	clock llm.Clock

	mu      sync.Mutex
	scripts map[string]*script
	calls   []llm.Call
}

type script struct {
	replies []Reply
	next    int
}

var _ llm.Provider = (*Provider)(nil)

// NewProvider returns an empty fake provider. clock may be nil when no reply is delayed.
func NewProvider(name string, clock llm.Clock) *Provider {
	if name == "" {
		name = DefaultName
	}
	return &Provider{name: name, clock: clock, scripts: map[string]*script{}}
}

// Prompt renders the canonical prompt of a system prompt and messages; it is the recording key.
// The schema and the model are not part of it.
func Prompt(system string, msgs ...llm.Message) string {
	var b strings.Builder
	b.WriteString("[system]\n")
	b.WriteString(system)
	for _, m := range msgs {
		b.WriteString("\n[" + string(m.Role) + "]\n")
		b.WriteString(m.Content)
	}
	return b.String()
}

// Hash returns the SHA-256 of a canonical prompt, usable with RecordHash for long prompts.
func Hash(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// Record stores the replies for an exact canonical prompt (see Prompt).
func (p *Provider) Record(prompt string, replies ...Reply) {
	p.RecordHash(Hash(prompt), replies...)
}

// RecordHash stores the replies for the prompt with the given hash.
func (p *Provider) RecordHash(hash string, replies ...Reply) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.scripts[hash] = &script{replies: append([]Reply(nil), replies...)}
}

// On records replies for a system prompt and one user message.
func (p *Provider) On(system, user string, replies ...Reply) {
	p.Record(Prompt(system, llm.Message{Role: llm.RoleUser, Content: user}), replies...)
}

// Calls returns every call received, in order.
func (p *Provider) Calls() []llm.Call {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]llm.Call(nil), p.calls...)
}

// Name implements llm.Provider.
func (p *Provider) Name() string { return p.name }

// Call implements llm.Provider.
func (p *Provider) Call(ctx context.Context, call llm.Call) (llm.Result, error) {
	reply, err := p.next(call)
	if err != nil {
		return llm.Result{}, err
	}
	if reply.Delay > 0 {
		if err := p.wait(ctx, reply.Delay); err != nil {
			return llm.Result{}, err
		}
	}
	switch {
	case reply.Err != nil:
		return llm.Result{}, reply.Err
	case reply.Status != 0:
		return llm.Result{}, &llm.StatusError{Provider: p.name, Code: reply.Status, Message: "simulated failure"}
	}
	model := reply.Model
	if model == "" {
		model = call.Model
	}
	return llm.Result{Text: reply.Text, Model: model, Usage: reply.Usage}, nil
}

func (p *Provider) next(call llm.Call) (Reply, error) {
	prompt := Prompt(call.System, call.Messages...)
	hash := Hash(prompt)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, call)
	s, ok := p.scripts[hash]
	if !ok {
		return Reply{}, fmt.Errorf("%w: hash %s, prompt %q", ErrUnknownPrompt, hash, excerpt(prompt))
	}
	if len(s.replies) == 0 {
		return Reply{}, fmt.Errorf("%w: hash %s", ErrNoReplies, hash)
	}
	reply := s.replies[s.next]
	if s.next < len(s.replies)-1 {
		s.next++
	}
	return reply, nil
}

func (p *Provider) wait(ctx context.Context, d time.Duration) error {
	if p.clock == nil {
		return ErrNoClock
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.clock.After(d):
		return nil
	}
}

func excerpt(s string) string {
	const maxLen = 120
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
