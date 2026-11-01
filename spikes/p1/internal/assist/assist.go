// Package assist asks the dev only what the cascade cannot deduce (assisted flow, HU-EJE-04).
//
// Throwaway P1 code. Answers can come from a terminal or from a pre-filled answers file.
package assist

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Question is one concrete thing the tool needs from the dev.
type Question struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Reason string `json:"reason"` // the error or finding that triggered it
}

// ErrNeedsAnswer is returned in non-interactive mode when an answer is missing.
var ErrNeedsAnswer = errors.New("an answer from the dev is required")

// Asker collects answers and remembers every question asked.
type Asker struct {
	Known       map[string]string
	Interactive bool
	In          io.Reader
	Out         io.Writer
	Asked       []Question
}

// LoadAnswers reads a YAML map of question ID to answer. A missing file yields an empty map.
func LoadAnswers(path string) (map[string]string, error) {
	answers := map[string]string{}
	if path == "" {
		return answers, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return answers, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read answers: %w", err)
	}
	if err := yaml.Unmarshal(data, &answers); err != nil {
		return nil, fmt.Errorf("parse answers: %w", err)
	}
	return answers, nil
}

// Ask returns the known answer or asks the dev. Every question is recorded, also when the answer
// comes from the answers file, so the report counts what the dev had to provide.
func (a *Asker) Ask(q Question) (string, error) {
	a.Asked = append(a.Asked, q)
	if v, ok := a.Known[q.ID]; ok {
		return v, nil
	}
	if !a.Interactive {
		return "", fmt.Errorf("%w: %s: %s", ErrNeedsAnswer, q.ID, q.Text)
	}
	fmt.Fprintf(a.Out, "\n? %s\n  motivo: %s\n  (termina la respuesta con una línea vacía)\n> ", q.Text, q.Reason)
	answer, err := readBlock(a.In)
	if err != nil {
		return "", err
	}
	if a.Known == nil {
		a.Known = map[string]string{}
	}
	a.Known[q.ID] = answer
	return answer, nil
}

func readBlock(r io.Reader) (string, error) {
	sc := bufio.NewScanner(r)
	var lines []string
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" && len(lines) > 0 {
			break
		}
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("read answer: %w", err)
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}
