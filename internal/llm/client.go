package llm

import (
	"context"
	"fmt"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// ValidateStage is the stage name of the configuration check calls (HU-CLI-01).
const ValidateStage = "validate"

// Client is the gateway implementation returned by New. It is safe for concurrent use.
type Client struct {
	cfg      Config
	deps     Deps
	provider Provider
	budget   *budget
	schemas  *schemaCache
}

var _ Gateway = (*Client)(nil)

// Complete implements Gateway: budget check, transient retries, schema validation with bounded
// retries, and one usage record per provider call.
func (c *Client) Complete(ctx context.Context, req Request) (Response, error) {
	call, sch, err := c.prepare(req)
	if err != nil {
		return Response{}, err
	}
	out := Response{Provider: c.provider.Name(), Model: call.Model}
	var lastErr error
	for attempt := 1; attempt <= c.cfg.MaxOutputAttempts; attempt++ {
		if err := c.budget.check(req.Stage); err != nil {
			return Response{}, err
		}
		res, err := c.retrier().do(ctx, call)
		if err != nil {
			return Response{}, err
		}
		c.account(ctx, req, call.Model, res, true)
		out.Usage.InputTokens += res.Usage.InputTokens
		out.Usage.OutputTokens += res.Usage.OutputTokens
		out.Text = res.Text
		if res.Model != "" {
			out.Model = res.Model
		}
		if sch == nil {
			return out, nil
		}
		doc, verr := validateOutput(sch, res.Text)
		if verr == nil {
			out.JSON = doc
			return out, nil
		}
		lastErr = verr
		c.deps.Logger.WarnContext(ctx, "llm invalid output", "provider", c.provider.Name(),
			"stage", req.Stage, "attempt", attempt, "cause", verr.Error())
	}
	return Response{}, &OutputError{Stage: req.Stage, Attempts: c.cfg.MaxOutputAttempts, Cause: lastErr}
}

// Validate checks the key and every configured model with one minimal call each, before any stage
// starts (HU-CLI-01). Errors name the provider and match ErrUnauthorized or ErrModelNotFound.
// The calls are recorded as usage of ValidateStage but are not limited by the budget.
func (c *Client) Validate(ctx context.Context) error {
	models := []string{c.cfg.Model}
	if c.cfg.FastModel != "" && c.cfg.FastModel != c.cfg.Model {
		models = append(models, c.cfg.FastModel)
	}
	for _, model := range models {
		call := Call{Model: model, Messages: []Message{{Role: RoleUser, Content: "ping"}}, MaxTokens: 1}
		res, err := c.retrier().do(ctx, call)
		if err != nil {
			return fmt.Errorf("llm: validating model %s: %w", model, err)
		}
		c.account(ctx, Request{Stage: ValidateStage}, model, res, false)
	}
	return nil
}

// Spent returns the tokens consumed by the run and by the given stage (CA-LLM-03.2).
func (c *Client) Spent(stage string) (run, inStage int64) {
	return c.budget.spent(stage)
}

// Provider returns the name of the provider in use.
func (c *Client) Provider() string { return c.provider.Name() }

func (c *Client) prepare(req Request) (Call, *jsonschema.Schema, error) {
	if len(req.Messages) == 0 {
		return Call{}, nil, fmt.Errorf("%w: no messages", ErrInvalidRequest)
	}
	if req.Tier != "" && req.Tier != TierFast && req.Tier != TierStrong {
		return Call{}, nil, fmt.Errorf("%w: unknown tier %q", ErrInvalidRequest, req.Tier)
	}
	var sch *jsonschema.Schema
	if len(req.Schema) > 0 {
		var err error
		if sch, err = c.schemas.get(req.Schema); err != nil {
			return Call{}, nil, err
		}
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = c.cfg.DefaultMaxTokens
	}
	call := Call{
		Model:     c.cfg.model(req.Tier),
		System:    req.System,
		Messages:  req.Messages,
		Schema:    req.Schema,
		MaxTokens: maxTokens,
	}
	return call, sch, nil
}

func (c *Client) retrier() *retrier {
	return &retrier{
		policy:   c.cfg.Retry,
		provider: c.provider,
		clock:    c.deps.Clock,
		sleeper:  c.deps.Sleeper,
		rand:     c.deps.Rand,
		log:      c.deps.Logger,
	}
}

// account adds the call to the budget and reports it (CA-OBS-01.1). A failing recorder is logged and
// does not fail the call, so telemetry problems never lose an already paid answer.
func (c *Client) account(ctx context.Context, req Request, model string, res Result, counted bool) {
	if res.Model != "" {
		model = res.Model
	}
	if counted {
		c.budget.add(req.Stage, res.Usage)
	}
	if c.deps.Recorder == nil {
		return
	}
	rec := telemetry.UsageRecord{
		Time:         c.deps.Clock.Now().UTC(),
		Stage:        req.Stage,
		Session:      req.Session,
		Provider:     c.provider.Name(),
		Model:        model,
		InputTokens:  res.Usage.InputTokens,
		OutputTokens: res.Usage.OutputTokens,
	}
	if err := c.deps.Recorder.Record(ctx, rec); err != nil {
		c.deps.Logger.WarnContext(ctx, "llm usage not recorded", "stage", req.Stage, "error", err.Error())
	}
}
