package telemetry

import (
	"context"
	"fmt"
	"io"
	"log/slog"
)

// DefaultStage is the stage logged for events emitted outside any pipeline stage.
const DefaultStage = "cli"

// LoggerOptions configures NewLogger.
type LoggerOptions struct {
	// Level is the minimum level logged. Defaults to slog.LevelInfo.
	Level slog.Leveler
	// Stage is logged for events whose logger has no stage. Defaults to DefaultStage.
	Stage string
	// Clock, when set, stamps every event instead of the record time, for deterministic tests.
	Clock Clock
}

// NewLogger returns the Camtidev logger: one JSON object per line with time, level, stage and
// msg (CA-ORQ-04.1), with every secret-shaped value in the message and attributes masked
// (CA-ORQ-04.2). Set the stage with WithStage.
func NewLogger(w io.Writer, opts LoggerOptions) *slog.Logger {
	if opts.Level == nil {
		opts.Level = slog.LevelInfo
	}
	if opts.Stage == "" {
		opts.Stage = DefaultStage
	}
	inner := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: opts.Level})
	return slog.New(&maskingHandler{
		inner:        inner,
		masker:       NewMasker(),
		clock:        opts.Clock,
		defaultStage: opts.Stage,
	})
}

// WithStage returns a logger whose events carry the given stage.
func WithStage(logger *slog.Logger, stage string) *slog.Logger {
	return logger.With(slog.String(StageKey, stage))
}

// maskingHandler masks secrets and guarantees the stage attribute before delegating to inner.
type maskingHandler struct {
	inner        slog.Handler
	masker       *Masker
	clock        Clock
	defaultStage string
	// hasStage is true once a top-level stage attribute was added with WithAttrs.
	hasStage bool
	// grouped is true once WithGroup was called; later attributes are not top level.
	grouped bool
}

// Enabled reports whether the inner handler logs the level.
func (h *maskingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle masks the record and adds the default stage when none is set.
func (h *maskingHandler) Handle(ctx context.Context, r slog.Record) error {
	t := r.Time
	if h.clock != nil {
		t = h.clock.Now()
	}
	out := slog.NewRecord(t, r.Level, h.masker.Mask(r.Message), r.PC)
	hasStage := h.hasStage
	r.Attrs(func(a slog.Attr) bool {
		if !h.grouped && a.Key == StageKey {
			hasStage = true
		}
		out.AddAttrs(h.maskAttr(a))
		return true
	})
	if !hasStage {
		out.AddAttrs(slog.String(StageKey, h.defaultStage))
	}
	if err := h.inner.Handle(ctx, out); err != nil {
		return fmt.Errorf("write log: %w", err)
	}
	return nil
}

// WithAttrs masks the attributes and remembers whether they set the stage.
func (h *maskingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := *h
	masked := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if !h.grouped && a.Key == StageKey {
			next.hasStage = true
		}
		masked = append(masked, h.maskAttr(a))
	}
	next.inner = h.inner.WithAttrs(masked)
	return &next
}

// WithGroup fixes the default stage at top level before opening the group.
func (h *maskingHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	inner := h.inner
	if !h.hasStage {
		inner = inner.WithAttrs([]slog.Attr{slog.String(StageKey, h.defaultStage)})
		next.hasStage = true
	}
	next.inner = inner.WithGroup(name)
	next.grouped = true
	return &next
}

// maskAttr masks one attribute, recursing into groups.
func (h *maskingHandler) maskAttr(a slog.Attr) slog.Attr {
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		masked := make([]slog.Attr, 0, len(group))
		for _, g := range group {
			masked = append(masked, h.maskAttr(g))
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(masked...)}
	}
	if h.masker.IsSecretKey(a.Key) {
		return slog.String(a.Key, Redacted)
	}
	return slog.Attr{Key: a.Key, Value: h.maskValue(a.Value)}
}

// maskValue masks strings, errors, stringers and any other value whose text holds a secret.
func (h *maskingHandler) maskValue(v slog.Value) slog.Value {
	switch v.Kind() {
	case slog.KindString:
		return slog.StringValue(h.masker.Mask(v.String()))
	case slog.KindAny:
		return h.maskAny(v)
	default:
		return v
	}
}

func (h *maskingHandler) maskAny(v slog.Value) slog.Value {
	var text string
	switch x := v.Any().(type) {
	case error:
		text = x.Error()
	case fmt.Stringer:
		text = x.String()
	case []byte:
		text = string(x)
	default:
		text = fmt.Sprintf("%+v", x)
		if masked := h.masker.Mask(text); masked != text {
			return slog.StringValue(masked)
		}
		return v
	}
	return slog.StringValue(h.masker.Mask(text))
}
