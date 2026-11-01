package cli

import (
	"encoding/json"
	"fmt"
	"io"
)

// writeJSON writes v as indented JSON followed by a newline.
func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("cli: write json: %w", err)
	}
	return nil
}

// lines accumulates human-readable output and writes it once, so a failure leaves no partial text.
type lines struct {
	buf []byte
}

// add appends one line.
func (l *lines) add(format string, args ...any) {
	l.buf = fmt.Appendf(l.buf, format, args...)
	l.buf = append(l.buf, '\n')
}

// flush writes the accumulated lines to w.
func (l *lines) flush(w io.Writer) error {
	if _, err := w.Write(l.buf); err != nil {
		return fmt.Errorf("cli: write output: %w", err)
	}
	return nil
}
