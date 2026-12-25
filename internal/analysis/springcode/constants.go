package springcode

import (
	"context"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/codefile"
)

// constant matches a constant with a number or a text; the ones of an interface have no modifiers.
var constant = regexp.MustCompile(`(?m)^\s*(?:(?:public|protected|private|static|final)\s+)*` +
	`(?:int|long|short|Integer|Long|String)\s+([A-Z][A-Z0-9_]*)\s*=\s*(?:"((?:[^"\\\n]|\\.)*)"|(-?[\d_]+)[lL]?)\s*;`)

// Constants returns the constants of the classes of the Spring application at component, by "Class.NAME": an annotation
// often takes its limit from one of another file.
func Constants(ctx context.Context, dir, component string) (map[string]string, error) {
	files, err := codefile.Load(ctx, dir, filepath.Join(dir, filepath.FromSlash(component)), func(name string) bool {
		return strings.HasSuffix(name, ".java")
	})
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, f := range files {
		class := strings.TrimSuffix(path.Base(f.Rel), ".java")
		for _, m := range constant.FindAllSubmatch(f.Src, -1) {
			value := strings.ReplaceAll(string(m[3]), "_", "")
			if value == "" {
				value = strings.ReplaceAll(string(m[2]), `\\`, `\`)
			}
			out[class+"."+string(m[1])] = value
		}
	}
	return out, nil
}
