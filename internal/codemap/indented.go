package codemap

import (
	"regexp"
	"strings"
)

var (
	indentedTag = regexp.MustCompile(`^%?([a-zA-Z][\w-]*)?((?:[.#][\w-]+)*)`)
	slimAttr    = regexp.MustCompile(`^\s*([\w:@.-]+)=("[^"]*"|'[^']*'|[^\s"'=>][^\s]*)`)
	hamlAttr    = regexp.MustCompile(`:?["']?([\w-]+)["']?\s*(?:=>|:)\s*("[^"]*"|'[^']*'|[^,{}]+)`)
	engineStart = regexp.MustCompile(`^(?::\w+|(?:javascript|css|scss|sass|coffee|markdown|ruby):)\s*$`)
	rubyOutput  = regexp.MustCompile(`^(?:==?|!=|&=)[<>]?\s*`)
	shorthand   = regexp.MustCompile(`([.#])([\w-]+)`)
)

// indented are the templates whose tags have no end: the indentation says what is inside of what.
var indented = map[string]bool{".slim": true, ".haml": true}

// asERB writes a template of Slim or Haml as the ERB that it means, line by line, so one reader is enough for the three
// and each thing keeps its line.
func asERB(text, ext string) string {
	w := erbWriter{haml: ext == ".haml"}
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		in, line := indent(lines[i]), strings.TrimSpace(lines[i])
		if line == "" {
			w.out.WriteByte('\n')
			continue
		}
		joined := 1
		for continues(line, w.haml) && i+joined < len(lines) {
			line = strings.TrimRight(strings.TrimSuffix(line, `\`), " ") + " " + strings.TrimSpace(lines[i+joined])
			joined++
		}
		if w.skipping(in, line) {
			line = ""
		}
		w.line(in, line)
		if next := nextLine(lines[i+joined:]); next <= in {
			w.close(next)
		}
		w.out.WriteString(strings.Repeat("\n", joined))
		i += joined - 1
	}
	w.close(-1)
	return strings.TrimSuffix(w.out.String(), "\n") // the last line of the text has no end
}

// nextLine is the indentation of the first line with something, and -1 at the end.
func nextLine(lines []string) int {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return indent(l)
		}
	}
	return -1
}

// continues reports whether the order of a line goes on in the next one.
func continues(line string, haml bool) bool {
	if strings.HasSuffix(line, `\`) {
		return true
	}
	ruby := rubyOutput.MatchString(line) || strings.HasPrefix(line, "-") || strings.Contains(line, " = ") ||
		haml && strings.ContainsAny(line, "{=")
	return ruby && strings.HasSuffix(line, ",")
}

// voidTag are the tags that have nothing inside.
var voidTag = map[string]bool{"input": true, "img": true, "br": true, "hr": true, "meta": true, "link": true}

type openTag struct {
	in   int
	name string
}

type erbWriter struct {
	haml bool
	out  strings.Builder
	open []openTag
	// skip is the indentation of a block that is not of the page, such as a script, and 0 outside of them.
	skip int
}

// skipping reports whether a line belongs to a comment or to a block of another language.
func (w *erbWriter) skipping(in int, line string) bool {
	if w.skip > 0 && in >= w.skip {
		return true
	}
	w.skip = 0
	if engineStart.MatchString(line) || strings.HasPrefix(line, "/") || strings.HasPrefix(line, "-#") {
		w.skip = in + 1
		return true
	}
	return false
}

// close writes the end of the tags that are not over a line with this indentation.
func (w *erbWriter) close(in int) {
	for n := len(w.open); n > 0 && w.open[n-1].in >= in; n = len(w.open) {
		w.out.WriteString("</" + w.open[n-1].name + ">")
		w.open = w.open[:n-1]
	}
}

func (w *erbWriter) line(in int, line string) {
	if line == "" {
		return
	}
	w.close(in)
	switch {
	case rubyOutput.MatchString(line):
		w.out.WriteString("<%= " + rubyOutput.ReplaceAllString(line, "") + " %>")
	case strings.HasPrefix(line, "-"):
		w.out.WriteString("<% " + strings.TrimSpace(line[1:]) + " %>")
	case strings.HasPrefix(line, "<"), strings.HasPrefix(line, "!!!"), strings.HasPrefix(line, "doctype"):
		w.out.WriteString(line)
	case line[0] == '|' || line[0] == '\'':
		w.out.WriteString(strings.TrimSpace(line[1:]))
	case w.haml && line[0] != '%' && line[0] != '.' && line[0] != '#':
		w.out.WriteString(line)
	default:
		w.tag(in, line)
	}
}

// tag writes a line that begins with a tag: its attributes and what it has in the same line.
func (w *erbWriter) tag(in int, line string) {
	m := indentedTag.FindStringSubmatch(line)
	name, rest := cmpOr(m[1], "div"), line[len(m[0]):]
	w.out.WriteString("<" + name)
	for _, s := range shorthand.FindAllStringSubmatch(m[2], -1) {
		w.out.WriteString(map[string]string{".": ` class="`, "#": ` id="`}[s[1]] + s[2] + `"`)
	}
	if w.haml {
		rest = w.hamlAttrs(rest)
	} else {
		for a := slimAttr.FindStringSubmatch(rest); a != nil; a = slimAttr.FindStringSubmatch(rest) {
			w.attr(a[1], a[2])
			rest = rest[len(a[0]):]
		}
	}
	w.out.WriteString(">")
	if !voidTag[name] {
		w.open = append(w.open, openTag{in, name})
	}
	rest = strings.TrimSpace(strings.TrimLeft(rest, "<>"))
	if rubyOutput.MatchString(rest) {
		rest = "<%= " + rubyOutput.ReplaceAllString(rest, "") + " %>"
	}
	w.out.WriteString(rest)
}

func (w *erbWriter) hamlAttrs(rest string) string {
	for rest != "" && (rest[0] == '{' || rest[0] == '(') {
		end := closing(rest, 0)
		if end < 0 {
			break
		}
		if rest[0] == '{' {
			for _, a := range hamlAttr.FindAllStringSubmatch(rest[1:end], -1) {
				w.attr(a[1], strings.TrimSpace(a[2]))
			}
		} else {
			w.out.WriteString(" " + rest[1:end])
		}
		rest = rest[end+1:]
	}
	return rest
}

// attr writes an attribute; a value that Ruby calculates is written as ERB does.
func (w *erbWriter) attr(name, value string) {
	if value == "" || value[0] != '"' && value[0] != '\'' {
		value = `"<%= ` + strings.ReplaceAll(value, `"`, "'") + ` %>"`
	}
	w.out.WriteString(" " + name + "=" + value)
}
