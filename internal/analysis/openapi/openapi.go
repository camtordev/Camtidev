package openapi

import (
	"context"
	"fmt"
	"log/slog"
	"sort"

	"github.com/camtordev/bunji/internal/analysis"
)

// Extractor imports the OpenAPI documents of the copy.
type Extractor struct {
	logger *slog.Logger
}

var _ analysis.Extractor = (*Extractor)(nil)

// New returns an Extractor that logs its warnings to logger.
func New(logger *slog.Logger) *Extractor {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Extractor{logger: logger}
}

// Extract finds and imports the documents of the project at dir. No document is not an error: the absence is
// reported as a source (CA-ANA-03.2). An invalid document is dropped with a warning and gives no facts (CA-ANA-03.3).
func (e *Extractor) Extract(ctx context.Context, dir string, _ analysis.StackReport) (analysis.Extraction, error) {
	out := analysis.Extraction{Facts: []analysis.Fact{}, Unparsed: []analysis.Unparsed{}}
	docs, err := find(dir)
	if err != nil {
		return out, fmt.Errorf("openapi: find documents: %w", err)
	}
	if len(docs) == 0 {
		out.Sources = []analysis.Source{{Name: SourceName, Status: analysis.SourceAbsent}}
		return out, nil
	}
	for _, rel := range docs {
		src := analysis.Source{Name: SourceName, File: rel, Status: analysis.SourceImported}
		doc, err := load(dir, rel)
		if err != nil {
			e.logger.WarnContext(ctx, "OpenAPI document discarded", "file", rel, "reason", err.Error())
			src.Status, src.Detail = analysis.SourceInvalid, err.Error()
			out.Sources = append(out.Sources, src)
			continue
		}
		doc.importOps()
		out.Facts = append(out.Facts, doc.facts...)
		out.Sources = append(out.Sources, src)
	}
	sort.SliceStable(out.Facts, func(i, j int) bool { return out.Facts[i].Subject < out.Facts[j].Subject })
	return out, nil
}

// SourceName is the name of this source in sources.json.
const SourceName = "openapi"

func load(dir, rel string) (*document, error) {
	data, err := readFile(dir, rel)
	if err != nil {
		return nil, err
	}
	return parse(rel, data)
}
