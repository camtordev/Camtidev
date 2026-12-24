package seed

import (
	"context"
	"io/fs"
	"path/filepath"
	"regexp"
)

// plainPath is a path that is safe to quote in a shell; the names of the analyzed project are data.
var plainPath = regexp.MustCompile(`^[A-Za-z0-9._/@-]+$`)

// migratePrisma applies the migrations of Prisma, which no framework runs by itself, when the project has them and the
// sandbox database is still empty: a project whose start command migrates keeps its tables (CA-DAT-01.1).
func (p *Preparer) migratePrisma(ctx context.Context, in Input, rep *Report) error {
	if in.Database == nil || in.SrcDir == "" {
		return nil
	}
	schema := prismaSchema(in.SrcDir)
	if schema == "" {
		return nil
	}
	if s, err := introspect(ctx, in.System, *in.Database); err != nil || len(s.Tables) > 0 {
		return nil
	}
	ad := adapter{migrate: "npx --no-install prisma migrate deploy --schema '" + schema + "'"}
	if err := p.migrate(ctx, in, ad, rep); err != nil {
		return err
	}
	p.readSchema(ctx, in, rep)
	return nil
}

// prismaSchema returns the path, relative to src, of the first schema.prisma with a migrations folder next to it; ""
// when there is none.
func prismaSchema(src string) string {
	found := ""
	_ = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable folder only means that no schema was found in it
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.IsDir() || d.Name() != "schema.prisma" {
			return nil
		}
		if m, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "migrations", "*", "migration.sql")); len(m) == 0 {
			return nil
		}
		if rel, err := filepath.Rel(src, path); err == nil && plainPath.MatchString(rel) {
			found = filepath.ToSlash(rel)
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
