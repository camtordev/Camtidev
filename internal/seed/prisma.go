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
// sandbox database is still empty: a project whose start command migrates keeps its tables (CA-DAT-01.1). One without
// migrations creates its tables from the schema, as its author does (Health-Care); a failure there is only a warning,
// since the project does not say that it is the way.
func (p *Preparer) migratePrisma(ctx context.Context, in Input, rep *Report) error {
	if in.Database == nil || in.SrcDir == "" {
		return nil
	}
	schema, migrates := prismaSchema(in.SrcDir)
	if schema == "" {
		return nil
	}
	if s, err := introspect(ctx, in.System, *in.Database); err != nil || len(s.Tables) > 0 {
		return nil
	}
	ad := adapter{migrate: "npx --no-install prisma migrate deploy --schema '" + schema + "'"}
	if !migrates {
		// The option disappeared in Prisma 7, where the command no longer generates the client.
		ad.migrate = "npx --no-install prisma db push --skip-generate --schema '" + schema +
			"' || npx --no-install prisma db push --schema '" + schema + "'"
	}
	if err := p.migrate(ctx, in, ad, rep); err != nil && migrates {
		return err
	}
	p.readSchema(ctx, in, rep)
	return nil
}

// prismaSchema returns the path, relative to src, of the first schema.prisma with a migrations folder next to it and
// true, or of the first one without it; "" when there is none.
func prismaSchema(src string) (string, bool) {
	found, migrates := "", false
	_ = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // an unreadable folder only means that no schema was found in it
		}
		if d.IsDir() && (d.Name() == "node_modules" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		rel, rerr := filepath.Rel(src, path)
		if d.IsDir() || d.Name() != "schema.prisma" || rerr != nil || !plainPath.MatchString(rel) {
			return nil
		}
		if m, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "migrations", "*", "migration.sql")); len(m) > 0 {
			found, migrates = filepath.ToSlash(rel), true
			return filepath.SkipAll
		}
		if found == "" {
			found = filepath.ToSlash(rel)
		}
		return nil
	})
	return found, migrates
}
