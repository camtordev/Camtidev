package stack

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/camtordev/bunji/adapters"
	"github.com/camtordev/bunji/internal/analysis"
)

// skipDirs are never read: dependencies, build output and bunji's own folder.
var skipDirs = []string{".git", "node_modules", "vendor", "dist", "build", "target", ".next", ".bunji",
	"__pycache__", "testdata", "bower_components", "jspm_packages", "site-packages"}

// maxDepth is how many folders below the root are read.
const maxDepth = 3

// maxRead caps what is read from one file.
const maxRead = 1 << 20

// Detector is the analysis.Detector backed by declarative rules.
type Detector struct {
	rules Rules
}

var _ analysis.Detector = (*Detector)(nil)

// New returns a Detector with the rules of files (see LoadRules).
func New(files fs.FS) (*Detector, error) {
	rules, err := LoadRules(files)
	if err != nil {
		return nil, err
	}
	return &Detector{rules: rules}, nil
}

// NewEmbedded returns a Detector with the rules embedded in the binary.
func NewEmbedded() (*Detector, error) { return New(adapters.Files()) }

// scan is one walk of a project: its files, in order, and a cache of what was read from them.
type scan struct {
	root  string
	files []string // slash-separated, relative to root, sorted
	cache map[string][]byte
	codes map[string]string // the same without comments, see code
}

func (s *scan) read(rel string) []byte {
	if data, ok := s.cache[rel]; ok {
		return data
	}
	f, err := os.Open(filepath.Join(s.root, filepath.FromSlash(rel)))
	if err != nil {
		s.cache[rel] = nil
		return nil
	}
	defer func() { _ = f.Close() }()
	data, _ := io.ReadAll(io.LimitReader(f, maxRead))
	data = analysis.DecodeText(data)
	s.cache[rel] = data // before the includes, so that a file that includes itself ends
	if path.Base(rel) == "requirements.txt" || strings.HasPrefix(path.Base(folder(rel)), "requirements") {
		s.cache[rel] = s.withIncludes(rel, data)
	}
	return s.cache[rel]
}

// requirementsInclude matches a line of a requirements file that includes another one: "-r requirements/prod.txt".
var requirementsInclude = regexp.MustCompile(`(?m)^\s*(?:-r|--requirement)[ =]\s*(\S+)`)

// withIncludes adds to a requirements file the ones that it includes, relative to its folder: projects split them by
// environment, and the framework may be only in the common one (flasky).
func (s *scan) withIncludes(rel string, data []byte) []byte {
	out := slices.Clone(data)
	for _, m := range requirementsInclude.FindAllSubmatch(data, -1) {
		included := path.Join(folder(rel), string(m[1]))
		if s.has(included) {
			out = append(append(out, '\n'), s.read(included)...)
		}
	}
	return out
}

func (s *scan) has(rel string) bool { return slices.Contains(s.files, rel) }

// DetectStack walks the project and applies the rules.
func (d *Detector) DetectStack(ctx context.Context, dir string) (analysis.StackReport, error) {
	s := &scan{root: dir, cache: map[string][]byte{}}
	if err := s.walk(ctx); err != nil {
		return analysis.StackReport{}, err
	}
	rep := analysis.StackReport{Components: d.components(s), Containers: containers(s),
		ServiceHints: []analysis.ServiceHint{}, Unknown: []analysis.Unknown{},
	}
	rep.Databases = d.databaseEngines(s, rep.Components)
	rep.Mail = mailConfigured(s)
	rep.Login = loginConfigured(s)
	rep.Storage = storageConfigured(s)
	rep.Redis = redisDeclared(s)
	rep.ServiceHints = serviceHints(s)
	assignPorts(s, rep.Components)
	for _, c := range rep.Components {
		if c.Framework == analysis.FrameworkUnknown {
			rep.Unknown = append(rep.Unknown, analysis.Unknown{
				Path: c.Path, Language: c.Language, Evidence: c.Evidence, Suggestion: suggestion(c),
			})
		}
	}
	return rep, nil
}

func suggestion(c analysis.Component) string {
	return fmt.Sprintf("the %s project in %q has no rule for its framework; "+
		"declare how to run it in .bunji/config.yml or add an adapter", c.Language, c.Path)
}

func (s *scan) walk(ctx context.Context) error {
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("stack: %w", cerr)
		}
		rel, _ := filepath.Rel(s.root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			tooDeep := strings.Count(rel, "/") >= maxDepth
			if p != s.root && (slices.Contains(skipDirs, d.Name()) || tooDeep) {
				return filepath.SkipDir
			}
			return nil
		}
		s.files = append(s.files, rel)
		return nil
	})
	if err != nil {
		return fmt.Errorf("stack: read project: %w", err)
	}
	sort.Strings(s.files)
	s.withoutCopies()
	return nil
}

// folder returns the folder of a file, "." for the root.
func folder(rel string) string { return path.Dir(rel) }
