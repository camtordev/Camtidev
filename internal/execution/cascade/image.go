package cascade

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ImageOperations returns the operations that give to the image of a component what a log that is not of its build
// says that it lacks, as the preparation of the data does (E-117): the extensions of PHP and the system packages that
// the candidates of a build would propose, all of them in one change, so the application is built once. With nothing
// to add, it returns nil.
func ImageOperations(rc recipe.Recipe, component, log, src string) []json.RawMessage {
	c, ok := rc.Component(component)
	if !ok {
		return nil
	}
	dir := ""
	if src != "" {
		dir = filepath.Join(src, filepath.FromSlash(c.Path))
	}
	f := &sandbox.Failure{Stage: sandbox.StageStart, Component: component, Log: log}
	var extensions []string
	var ops []RepairOp
	for _, x := range phpExtensionCandidates(rc, f, c, dir) {
		if !phpNoDriver.MatchString(log) || len(extensions) == 0 {
			extensions = append(extensions, strings.TrimPrefix(x.ID, "php-extension:"))
		}
	}
	if len(extensions) > 0 {
		with := c // each extension joins the ones of the one before
		var op RepairOp
		for _, ext := range extensions {
			op = phpExtensionOp(with, ext)
			with.BuildEnv = map[string]string{railpackPHPExtensions: op.Value}
		}
		ops = append(ops, op)
	}
	for _, x := range systemPackageCandidates(rc, f, c, dir) {
		if !slices.ContainsFunc(ops, func(o RepairOp) bool { return o.Name == x.Operations[0].Name }) {
			ops = append(ops, x.Operations...)
		}
	}
	out := make([]json.RawMessage, 0, len(ops))
	for _, op := range ops {
		raw, err := json.Marshal(op)
		if err == nil {
			out = append(out, raw)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
