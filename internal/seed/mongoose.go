package seed

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/seed/documents"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// mongooseTimeout stops the scripts that load the models of the application.
const mongooseTimeout = 3 * time.Minute

// packageDepth is how deep a package.json of the application can be (packages/api/package.json).
const packageDepth = 3

// nodeRunner runs scripts in the web component.
type nodeRunner struct{ sys System }

func (r nodeRunner) Node(ctx context.Context, env map[string]string, script string) (string, error) {
	return r.sys.Exec(ctx, r.sys.WebComponent(), env, "node", "-e", script)
}

// usesMongoose reports whether a package.json of the project depends on Mongoose.
func usesMongoose(src string) bool {
	if src == "" {
		return false
	}
	found := false
	_ = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return fs.SkipDir
		}
		rel, _ := filepath.Rel(src, path)
		if d.IsDir() {
			hidden := strings.HasPrefix(d.Name(), ".") && rel != "."
			if d.Name() == "node_modules" || hidden || strings.Count(rel, string(filepath.Separator)) >= packageDepth {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "package.json" && dependsOnMongoose(path) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

// declaredUsers returns the test users with a password of config.yml, as the application keeps it.
func (p *Preparer) declaredUsers(ctx context.Context, in Input) []synth.User {
	var out []synth.User
	for _, role := range in.Roles {
		for _, u := range role.Users {
			if u.Password == "" {
				continue
			}
			if hash := p.hashOf(ctx, in, UserRecord{Login: u.Login, Password: u.Password}); hash != "" {
				out = append(out, synth.User{Login: u.Login, Password: hash, Role: role.Name,
					Words: roleWords(in.SrcDir)})
			}
		}
	}
	return out
}

func dependsOnMongoose(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	return json.Unmarshal(data, &pkg) == nil && pkg.Dependencies["mongoose"] != ""
}

// fillCollections fills the empty collections of an application with Mongoose. It returns nil when there was none to
// look at. Nothing here stops the stage: the models are code of the application and may not load on their own.
func (p *Preparer) fillCollections(ctx context.Context, in Input, rep *Report) *synth.Report {
	if !usesMongoose(in.SrcDir) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, mongooseTimeout)
	defer cancel()
	users := p.declaredUsers(ctx, in)
	out, err := documents.Run(ctx, documents.Config{Users: users, Made: rep.noteUser,
		Runner: nodeRunner{sys: in.System}, Seed: in.Synthetic.Seed,
		Lang: in.Synthetic.Lang, Rows: in.Synthetic.Rows, RowsByTable: in.Synthetic.RowsByTable})
	if err != nil {
		p.deps.Logger.WarnContext(ctx, "collections not filled", "error", err)
		rep.Warnings = append(rep.Warnings, "synthetic data for MongoDB not completed: "+err.Error())
	}
	for _, w := range out.Warnings {
		p.deps.Logger.WarnContext(ctx, "synthetic data for MongoDB", "warning", w)
	}
	if len(out.Tables) == 0 {
		rep.Warnings = append(rep.Warnings, out.Warnings...)
		return nil
	}
	p.deps.Logger.InfoContext(ctx, "synthetic data generated", "collections", len(out.Tables))
	return out
}
