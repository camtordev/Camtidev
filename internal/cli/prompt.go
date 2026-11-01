package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/camtordev/camtidev/internal/execution"
)

// terminalAsker asks the questions of the assisted flow in the terminal (HU-EJE-04): the
// translated question with the error that triggered it, then one line of answer.
type terminalAsker struct {
	app  *App
	lang string
	in   *bufio.Reader
	out  io.Writer
}

func (a *App) newTerminalAsker(lang string) *terminalAsker {
	return &terminalAsker{app: a, lang: lang, in: bufio.NewReader(a.deps.In), out: a.deps.Err}
}

// Ask prints q and reads the answer. A block answer (several NAME=value lines) ends with an empty
// line.
func (t *terminalAsker) Ask(ctx context.Context, q execution.Question) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("cli: ask: %w", err)
	}
	_, _ = fmt.Fprintln(t.out, t.app.questionText(t.lang, q))
	_, _ = fmt.Fprint(t.out, "> ")
	var lines []string
	for {
		line, err := t.in.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(line) == "" && len(lines) > 0 {
			break
		}
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
		if err != nil || !multiline(q) {
			break
		}
	}
	answer := strings.TrimSpace(strings.Join(lines, "\n"))
	if answer == "" {
		return "", &execution.QuestionError{Question: q}
	}
	return answer, nil
}

func multiline(q execution.Question) bool {
	return q.Kind == "build_variable" || q.Kind == "service"
}

// questionText translates q: its kind, subject and triggering error.
func (a *App) questionText(lang string, q execution.Question) string {
	text := a.tr.T(lang, keyQuestionPrefix+string(q.Kind), q.Subject, q.Component, strings.Join(q.Options, ", "))
	return a.tr.T(lang, keyQuestionFormat, q.ID, text, q.Error)
}
