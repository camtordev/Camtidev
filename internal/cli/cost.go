package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/camtordev/camtidev/internal/telemetry"
)

// costCommand shows the token usage and its cost, as text or as JSON (cost.schema.json).
func (a *App) costCommand(lang string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "cost",
		Short: a.tr.T(lang, keyCmdPrefix+"cost"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			report, err := a.loadCost(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), withEmptyMaps(report))
			}
			return a.printCost(cmd.OutOrStdout(), lang, report)
		},
	}
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

// loadCost reads the usage report from the injected source.
func (a *App) loadCost(ctx context.Context) (telemetry.CostReport, error) {
	if a.deps.Cost == nil {
		return telemetry.CostReport{}, &UserError{Key: keyNoCost, Err: ErrNoData}
	}
	report, err := a.deps.Cost.Cost(ctx)
	if errors.Is(err, ErrNoData) {
		return telemetry.CostReport{}, &UserError{Key: keyNoCost, Err: err}
	}
	if err != nil {
		return telemetry.CostReport{}, fmt.Errorf("cli: read cost report: %w", err)
	}
	return report, nil
}

// withEmptyMaps replaces nil maps so the JSON has objects instead of null.
func withEmptyMaps(r telemetry.CostReport) telemetry.CostReport {
	if r.ByStage == nil {
		r.ByStage = map[string]telemetry.Totals{}
	}
	if r.BySession == nil {
		r.BySession = map[string]telemetry.Totals{}
	}
	if r.ByDay == nil {
		r.ByDay = map[string]telemetry.Totals{}
	}
	return r
}

// printCost writes the report as translated text, with every group sorted by key.
func (a *App) printCost(w io.Writer, lang string, r telemetry.CostReport) error {
	var out lines
	t := r.Total
	out.add("%s", a.tr.T(lang, keyCostTotal, t.Calls, t.InputTokens, t.OutputTokens, t.CostUSD))
	a.addGroup(&out, lang, keyCostByStage, r.ByStage)
	a.addGroup(&out, lang, keyCostBySession, r.BySession)
	a.addGroup(&out, lang, keyCostByDay, r.ByDay)
	return out.flush(w)
}

// addGroup appends one titled group of totals; an empty group is omitted.
func (a *App) addGroup(out *lines, lang, titleKey string, group map[string]telemetry.Totals) {
	if len(group) == 0 {
		return
	}
	out.add("%s", a.tr.T(lang, titleKey))
	keys := slices.Sorted(maps.Keys(group))
	width := 0
	for _, key := range keys {
		width = max(width, len(key))
	}
	for _, key := range keys {
		t := group[key]
		row := a.tr.T(lang, keyCostRow, t.Calls, t.InputTokens, t.OutputTokens, t.CostUSD)
		out.add("  %-*s  %s", width, key, row)
	}
}
