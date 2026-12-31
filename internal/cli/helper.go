package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/camtordev/bunji/internal/assist"
	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/llm"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/telemetry"
)

// helper completes the brain with the LLM: the rules and the accesses that the reader saw and could not explain, which
// it has to prove with a line, and what each screen, task and action is for.
type helper struct {
	gateway llm.Gateway
	// level is what the LLM can see: assist.None, assist.Map or assist.Code.
	level string
	// name is the model, for the manifest of the brain.
	name string
}

// answersDir keeps the answers of the LLM by question in the workspace, so a run that changes nothing asks nothing.
const answersDir = "answers"

// asker is the gateway as the model of the package assist.
type asker struct {
	helper
	tier llm.Tier
	dir  string
	mask *telemetry.Masker
}

func (h helper) asker(env pipeline.StageEnv, tier llm.Tier) asker {
	return asker{helper: h, tier: tier, dir: filepath.Join(env.Workspace.Root(), answersDir),
		mask: telemetry.NewMasker()}
}

func (a asker) Name() string { return a.name }

// Ask answers with what the model said before to the same question or, without it, asks. What looks like a secret in
// the code never leaves.
func (a asker) Ask(ctx context.Context, system, user string) (string, error) {
	user = a.clean(user)
	sum := sha256.Sum256([]byte(a.name + "\x00" + system + "\x00" + user))
	file := filepath.Join(a.dir, hex.EncodeToString(sum[:])+".txt")
	if data, err := os.ReadFile(file); err == nil {
		return string(data), nil
	}
	res, err := a.gateway.Complete(ctx, llm.Request{Stage: brainStageName, Tier: a.tier, System: system,
		Messages: []llm.Message{{Role: llm.RoleUser, Content: user}}})
	if err != nil {
		return "", fmt.Errorf("cli: ask the model: %w", err)
	}
	if err := errors.Join(os.MkdirAll(a.dir, 0o750), os.WriteFile(file, []byte(res.Text), 0o600)); err != nil {
		return "", fmt.Errorf("cli: keep the answer of the model: %w", err)
	}
	return res.Text, nil
}

// clean hides what looks like a secret in each text of a question, which is JSON.
func (a asker) clean(question string) string {
	var v any
	dec := json.NewDecoder(strings.NewReader(question))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return a.mask.Mask(question)
	}
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(a.cleaned(v)); err != nil {
		return a.mask.Mask(question)
	}
	return strings.TrimSpace(out.String())
}

func (a asker) cleaned(v any) any {
	switch x := v.(type) {
	case string:
		return a.mask.MaskCode(x)
	case []any:
		for i := range x {
			x[i] = a.cleaned(x[i])
		}
	case map[string]any:
		for k := range x {
			x[k] = a.cleaned(x[k])
		}
	}
	return v
}

// fill asks for the gaps of the code and returns how many bytes it sent. The brain is good without the answers,
// so a failure is only told.
func (h helper) fill(ctx context.Context, env pipeline.StageEnv, m *codemap.Map) int {
	if h.gateway == nil || h.level != assist.Code {
		return 0
	}
	use, err := assist.Fill(ctx, m, h.asker(env, llm.TierStrong))
	env.Logger.InfoContext(ctx, "gaps asked to the model", "asked", use.Asked, "bytes", use.Sent,
		"accepted", use.Accepted, "rejected", len(use.Rejected))
	for _, r := range use.Rejected {
		env.Logger.DebugContext(ctx, "answer rejected", "why", r)
	}
	if err != nil {
		env.Logger.WarnContext(ctx, "some gaps stay open", "error", err)
	}
	return use.Sent
}

// explain asks what each screen, task and action is for. The brain says all that was sent, with the bytes of before.
func (h helper) explain(ctx context.Context, env pipeline.StageEnv, b *bto.Brain, code map[string]string,
	sent int) {
	if h.gateway == nil || h.level == assist.None {
		return
	}
	if err := assist.Improve(ctx, b, h.asker(env, llm.TierFast), h.level, code); err != nil {
		env.Logger.WarnContext(ctx, "some texts of the model are missing", "error", err)
	}
	b.Manifest.LLM.Sent += sent
}
