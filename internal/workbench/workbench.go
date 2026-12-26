package workbench

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/telemetry"
)

// Limits of what one look returns.
const (
	maxFile    = 1 << 20
	maxText    = 12 << 10
	maxMatches = 40
	maxEntries = 200
	maxLine    = 240
)

// ErrLook is returned when the model asks for something that cannot be shown.
var ErrLook = errors.New("workbench: cannot show it")

// Look is one thing that the model asks to see; exactly one of its fields is set.
type Look struct {
	// Read is the path of a file, and From the line where to start.
	Read string `json:"read,omitempty"`
	From int    `json:"from,omitempty"`
	// List is the path of a folder.
	List string `json:"list,omitempty"`
	// Search is a regular expression to find in the code.
	Search string `json:"search,omitempty"`
}

// Project is the copy of the source that the model may look at.
type Project struct {
	dir    string
	masker *telemetry.Masker
}

// New returns the project at dir.
func New(dir string) *Project { return &Project{dir: dir, masker: telemetry.NewMasker()} }

// skippedDirs are the folders without code of the project; secretFile matches the files that keep its real secrets.
var (
	skippedDirs = []string{"node_modules", "vendor", ".git", ".venv", "venv", "__pycache__", "dist", "build", "target",
		".next", ".yarn", "coverage"}
	secretFile = regexp.MustCompile(`(?i)^\.env$|^\.env\.(?:local|prod\w*|dev\w*)$|\.(?:pem|key|p12|pfx|jks)$|` +
		`^id_(?:rsa|ed25519)$`)
	// codeFile matches the files of a programming language, where only a text between quotes can be a secret.
	codeFile   = regexp.MustCompile(`(?i)\.(?:py|rb|php|[cm]?[jt]sx?|java|kt|go|cs|vue|erb|twig)$`)
	binaryFile = regexp.MustCompile(`(?i)\.(?:png|jpe?g|gif|webp|ico|pdf|zip|gz|jar|war|woff2?|ttf|eot|mp[34]|` +
		`sqlite3?|db|lock|map)$`)
)

// Show returns what a look sees, ready for the model.
func (p *Project) Show(l Look) (string, error) {
	root, err := os.OpenRoot(p.dir)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLook, err)
	}
	defer func() { _ = root.Close() }()
	var text string
	switch {
	case l.Read != "":
		text, err = read(root, clean(l.Read), l.From)
	case l.List != "":
		text, err = list(root, clean(l.List))
	case l.Search != "":
		text, err = search(root, l.Search)
	default:
		return "", fmt.Errorf("%w: empty request", ErrLook)
	}
	if err != nil {
		return "", err
	}
	if codeFile.MatchString(l.Read) {
		return p.masker.MaskCode(text), nil
	}
	return p.masker.Mask(text), nil
}

// clean returns a path inside the project: the model may write it from its root.
func clean(name string) string {
	return path.Clean(strings.TrimLeft(strings.TrimPrefix(strings.TrimSpace(name), "./"), "/"))
}

func read(root *os.Root, name string, from int) (string, error) {
	if secretFile.MatchString(path.Base(name)) {
		return "", fmt.Errorf("%w: %s may have real secrets", ErrLook, name)
	}
	info, err := root.Stat(name)
	if err != nil || info.IsDir() || info.Size() > maxFile {
		return "", fmt.Errorf("%w: %s is not a readable file of the project", ErrLook, name)
	}
	data, err := root.ReadFile(name)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLook, err)
	}
	lines := strings.Split(strings.ToValidUTF8(string(data), ""), "\n")
	from = min(max(from, 1), len(lines))
	var b strings.Builder
	for i, line := range lines[from-1:] {
		if b.Len() > maxText {
			fmt.Fprintf(&b, "... (%d lines in all; ask again with from=%d)\n", len(lines), from+i)
			break
		}
		fmt.Fprintf(&b, "%d: %s\n", from+i, short(line))
	}
	return b.String(), nil
}

func list(root *os.Root, name string) (string, error) {
	entries, err := fs.ReadDir(root.FS(), name)
	if err != nil {
		return "", fmt.Errorf("%w: %s is not a folder of the project", ErrLook, name)
	}
	var b strings.Builder
	for i, e := range entries {
		if i == maxEntries {
			fmt.Fprintf(&b, "... (%d entries in all)\n", len(entries))
			break
		}
		b.WriteString(e.Name())
		if e.IsDir() {
			b.WriteByte('/')
		}
		b.WriteByte('\n')
	}
	return b.String(), nil
}

func search(root *os.Root, pattern string) (string, error) {
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return "", fmt.Errorf("%w: bad regular expression: %w", ErrLook, err)
	}
	var b strings.Builder
	found := 0
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case found >= maxMatches:
			return fs.SkipAll
		case d.IsDir():
			if slices.Contains(skippedDirs, d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		found += matches(root, p, d, re, maxMatches-found, &b)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrLook, err)
	}
	if found == 0 {
		return "no matches", nil
	}
	if found >= maxMatches {
		b.WriteString("... (there may be more: search for something more precise)\n")
	}
	return b.String(), nil
}

// matches writes the lines of a file where re matches, up to limit, and returns how many they are.
func matches(root *os.Root, p string, d fs.DirEntry, re *regexp.Regexp, limit int, b *strings.Builder) int {
	found, n := 0, 0
	for line := range strings.Lines(codeAt(root, p, d)) {
		n++
		if found < limit && re.MatchString(line) {
			fmt.Fprintf(b, "%s:%d: %s\n", p, n, short(strings.TrimSpace(line)))
			found++
		}
	}
	return found
}

// codeAt returns the text of a file of the code, or "" for one that is too large, not text or secret.
func codeAt(root *os.Root, p string, d fs.DirEntry) string {
	info, err := d.Info()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile || secretFile.MatchString(d.Name()) ||
		binaryFile.MatchString(d.Name()) {
		return ""
	}
	data, err := root.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(data)
}

func short(line string) string {
	line = strings.TrimRight(line, "\r\n")
	if len(line) <= maxLine {
		return line
	}
	return strings.ToValidUTF8(line[:maxLine], "") + "..."
}

// maxLooksAtOnce is how many things one answer of the model may ask to see.
const maxLooksAtOnce = 6

// ShowAll answers several looks in one text, each between markers; one that cannot be shown says why.
func (p *Project) ShowAll(looks []Look) string {
	var b strings.Builder
	for _, l := range looks[:min(len(looks), maxLooksAtOnce)] {
		text, err := p.Show(l)
		if err != nil {
			text = err.Error()
		}
		fmt.Fprintf(&b, "BEGIN %s\n%s\nEND\n", strings.Join(strings.Fields(l.Read+l.List+l.Search), " "), text)
	}
	if rest := len(looks) - maxLooksAtOnce; rest > 0 {
		fmt.Fprintf(&b, "the last %d were not shown: ask for at most %d at once\n", rest, maxLooksAtOnce)
	}
	return b.String()
}
