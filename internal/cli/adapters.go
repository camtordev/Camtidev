package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis/adapter"
)

// UserAdaptersDir is the folder where the user adds adapters: <user config dir>/bunji/adapters. It is empty when
// the system has no user config folder.
func UserAdaptersDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "bunji", "adapters")
}

// adapterInfo is one adapter in the output of the adapters command.
type adapterInfo struct {
	ID         string   `json:"id"`
	Version    int      `json:"version"`
	Frameworks []string `json:"frameworks"`
	Language   string   `json:"language"`
	Origin     string   `json:"origin"`
}

// adapterProblem is an adapter that did not load, with the place of the problem (CA-ANA-06.2).
type adapterProblem struct {
	File   string `json:"file"`
	Line   int    `json:"line,omitempty"`
	Column int    `json:"column,omitempty"`
	Reason string `json:"reason"`
}

// adaptersReport is the JSON of the adapters command.
type adaptersReport struct {
	Adapters []adapterInfo    `json:"adapters"`
	Problems []adapterProblem `json:"problems"`
}

func reportOf(l adapter.Loaded) adaptersReport {
	rep := adaptersReport{Adapters: []adapterInfo{}, Problems: []adapterProblem{}}
	for _, a := range l.Adapters {
		rep.Adapters = append(rep.Adapters, adapterInfo{
			ID: a.ID, Version: a.Version, Frameworks: a.Frameworks, Language: a.Language, Origin: a.Origin,
		})
	}
	for _, p := range l.Problems {
		rep.Problems = append(rep.Problems,
			adapterProblem{File: p.File, Line: p.Line, Column: p.Column, Reason: p.Reason})
	}
	return rep
}

// adaptersCommand lists the adapters with their version and frameworks (CA-ANA-06.3).
func (a *App) adaptersCommand(lang string) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "adapters",
		Short: a.tr.T(lang, keyCmdPrefix+"adapters"+keyShortSuffix),
		Args:  noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep := reportOf(adapter.LoadAll(adapters.Files(), a.deps.AdaptersDir))
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			return a.printAdapters(cmd.OutOrStdout(), lang, rep)
		},
	}
	cmd.Flags().BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

func (a *App) printAdapters(w io.Writer, lang string, rep adaptersReport) error {
	var out lines
	for _, ad := range rep.Adapters {
		out.add("%s", a.tr.T(lang, keyAdapterLine, ad.ID, ad.Version, strings.Join(ad.Frameworks, ", "), ad.Language,
			ad.Origin))
	}
	for _, p := range rep.Problems {
		where := p.File
		if p.Line > 0 {
			where = fmt.Sprintf("%s:%d:%d", where, p.Line, p.Column)
		}
		out.add("%s", a.tr.T(lang, keyAdapterProblem, where, p.Reason))
	}
	return out.flush(w)
}
