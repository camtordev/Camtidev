package chat

import (
	"context"
	"log/slog"
	"strings"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/llm"
)

// Stage names the calls of the assistant in the usage records.
const Stage = "chat"

// Question is what somebody asks.
type Question struct {
	Text string `json:"question"`
	// Role is the role of who asks; empty means that it is not known.
	Role string `json:"role,omitempty"`
	// Screen is the path where the person is; empty means that it is not known.
	Screen string `json:"screen,omitempty"`
	// Before are the last questions and answers, the oldest first.
	Before []Turn `json:"before,omitempty"`
}

// Turn is one question that was already answered.
type Turn struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// Step is one step of a guide: what to press or to fill, and where it is.
type Step struct {
	Text    string `json:"text"`
	Screen  string `json:"screen"`
	On      string `json:"on"`
	Capture string `json:"capture,omitempty"`
	Box     []int  `json:"box,omitempty"`
}

// Answer is what the assistant says.
type Answer struct {
	Text string `json:"answer"`
	// Known is false when the brain does not have the answer.
	Known bool `json:"known"`
	// Screen is the path of the screen that the answer is about, and Steps how to do it, calculated from the map.
	Screen string `json:"screen,omitempty"`
	Steps  []Step `json:"steps,omitempty"`
	// Sources are the records that prove the answer, and Sure tells that all were seen in the code and working.
	Sources []string `json:"sources,omitempty"`
	Sure    bool     `json:"sure"`
	// Model is the LLM that wrote the text; empty when nobody did.
	Model string `json:"model,omitempty"`
}

// Translator gives the fixed phrases.
type Translator interface {
	T(lang, key string, args ...any) string
}

// Options configure New.
type Options struct {
	// LLM writes the answers; nil answers with fixed phrases.
	LLM llm.Gateway
	// Tr has the fixed phrases. Required.
	Tr Translator
	// Lang is the language of the answers; empty means the one of the brain.
	Lang   string
	Logger *slog.Logger
}

// Assistant answers questions about one brain. It can be used by several people at the same time.
type Assistant struct {
	brain *bto.Brain
	idx   *index
	opt   Options
}

// New returns the assistant of a brain.
func New(b *bto.Brain, opt Options) *Assistant {
	if opt.Lang == "" {
		opt.Lang = b.Manifest.Lang
	}
	if opt.Lang == "" {
		opt.Lang = "es"
	}
	if opt.Logger == nil {
		opt.Logger = slog.New(slog.DiscardHandler)
	}
	return &Assistant{brain: b, idx: newIndex(b), opt: opt}
}

// maxQuestion is the longest question that is read, in bytes.
const maxQuestion = 1000

// Ask answers a question. When the LLM fails the answer comes from the fixed phrases, so there is always one.
func (a *Assistant) Ask(ctx context.Context, q Question) Answer {
	q.Text = strings.TrimSpace(q.Text)
	if len(q.Text) > maxQuestion {
		q.Text = strings.ToValidUTF8(q.Text[:maxQuestion], "")
	}
	if q.Text == "" {
		return a.unknown()
	}
	if a.opt.LLM != nil {
		out, err := a.reasoned(ctx, q)
		if err == nil {
			return out
		}
		a.opt.Logger.WarnContext(ctx, "the model could not answer", "error", err)
	}
	return a.plain(q)
}

func (a *Assistant) unknown() Answer { return Answer{Text: a.t("chat.unknown")} }

func (a *Assistant) t(key string, args ...any) string { return a.opt.Tr.T(a.opt.Lang, key, args...) }
