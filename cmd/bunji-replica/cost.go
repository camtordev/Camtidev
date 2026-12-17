package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/i18n"
	"github.com/camtordev/bunji/internal/replica"
	"github.com/camtordev/bunji/internal/telemetry"
)

// costCommand reports the LLM usage of the agent recorded in the state database, by session and by
// UTC day (HU-OBS-01, HU-OBS-02).
func costCommand(tr *i18n.Catalog, e env) *cobra.Command {
	var config string
	var asJSON bool
	cmd := &cobra.Command{Use: "cost", Short: tr.T(defaultLang, "replica.cmd.cost.short"), Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := replica.LoadConfig(config)
			if err != nil {
				return err
			}
			store, err := telemetry.OpenSQLiteStore(cmd.Context(), cfg.StateDB)
			if err != nil {
				return err
			}
			defer func() { _ = store.Close() }()
			recs, err := store.Load(cmd.Context())
			if err != nil {
				return err
			}
			report := telemetry.Aggregate(recs)
			if asJSON {
				enc := json.NewEncoder(e.out)
				enc.SetIndent("", "  ")
				return enc.Encode(report)
			}
			_, err = fmt.Fprint(e.out, costText(tr, cfg.Language, report))
			return err
		}}
	cmd.Flags().StringVar(&config, "config", "", "deployment configuration (replica.yml)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as JSON (schemas/cost.schema.json)")
	_ = cmd.MarkFlagRequired("config")
	return cmd
}

// costText writes the report as translated text, every group sorted by key.
func costText(tr *i18n.Catalog, lang string, r telemetry.CostReport) string {
	var b strings.Builder
	t := r.Total
	b.WriteString(tr.T(lang, "replica.cost.total", t.Calls, t.InputTokens, t.OutputTokens, t.CostUSD) + "\n")
	for _, g := range []struct {
		key   string
		group map[string]telemetry.Totals
	}{
		{"replica.cost.by_stage", r.ByStage}, {"replica.cost.by_session", r.BySession},
		{"replica.cost.by_day", r.ByDay},
	} {
		if len(g.group) == 0 {
			continue
		}
		b.WriteString(tr.T(lang, g.key) + "\n")
		keys := slices.Sorted(maps.Keys(g.group))
		width := 0
		for _, k := range keys {
			width = max(width, len(k))
		}
		for _, k := range keys {
			v := g.group[k]
			fmt.Fprintf(&b, "  %-*s  %s\n", width, k,
				tr.T(lang, "replica.cost.row", v.Calls, v.InputTokens, v.OutputTokens, v.CostUSD))
		}
	}
	return b.String()
}
