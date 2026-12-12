package llmextract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
	"github.com/camtordev/bunji/internal/model"
)

var (
	routeSubject = regexp.MustCompile(`^route:[A-Z]+ \S+$`)
	fieldSubject = regexp.MustCompile(`^field:[^.\s]+\.\S+$`)
	plainPred    = map[string]bool{"route": true, "route.middleware": true, "required": true, "type": true}
)

// rawFact is a fact as the model answers it; pointers tell a missing field from a zero one.
type rawFact struct {
	Subject   *string `json:"subject"`
	Predicate *string `json:"predicate"`
	Value     *string `json:"value"`
	Line      *int    `json:"line"`
}

// accept validates every fact of the answer and keeps only those that fit the schema (CA-ANA-05.2): a known
// subject and predicate, a text value and a line that exists in the file. It returns how many it dropped.
func accept(rel string, src []byte, raws []json.RawMessage) (facts []analysis.Fact, dropped int) {
	lines := strings.Split(string(src), "\n")
	sum := sha256.Sum256(src)
	hash := "sha256:" + hex.EncodeToString(sum[:])
	for _, raw := range raws {
		var rf rawFact
		if err := json.Unmarshal(raw, &rf); err != nil || !valid(rf, len(lines)) {
			dropped++
			continue
		}
		excerpt := strings.TrimSpace(lines[*rf.Line-1])
		if len(excerpt) > 200 {
			excerpt = excerpt[:200]
		}
		facts = append(facts, analysis.Fact{
			Subject: *rf.Subject, Predicate: *rf.Predicate, Value: *rf.Value, Origin: model.OriginLLM,
			Evidence: []model.Evidence{{
				Kind: model.EvidenceLLM, Ref: fmt.Sprintf("%s:%d", rel, *rf.Line), Hash: hash, Excerpt: excerpt,
			}},
		})
	}
	return facts, dropped
}

func valid(f rawFact, lineCount int) bool {
	if f.Subject == nil || f.Predicate == nil || f.Value == nil || f.Line == nil {
		return false
	}
	if !routeSubject.MatchString(*f.Subject) && !fieldSubject.MatchString(*f.Subject) {
		return false
	}
	p := *f.Predicate
	known := plainPred[p] || (strings.HasPrefix(p, "rule:") && len(p) > len("rule:"))
	return known && *f.Value != "" && *f.Line >= 1 && *f.Line <= lineCount
}
