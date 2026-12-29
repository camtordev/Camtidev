package synth

import (
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
)

// CloneUser adds a user as a copy of one that enters: its row, wherever the login is, and the rows of the other tables
// that belong only to it, such as its account or its profile. What lets the first one in lets the copy in, with the
// same password, whatever the tables, the hash or the marks of the application are; only the columns with its role are
// the ones of the new user. It reports whether it could; a
// login that is already there is left alone.
func CloneUser(ctx context.Context, cfg Config, from string, user User) (bool, error) {
	to := user.Login
	s, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return false, err
	}
	c := cloner{cfg: cfg, schema: s, d: dialect{cfg.Engine}, from: from, to: to}
	copied := false
	for _, t := range s.Tables {
		login := c.loginOf(ctx, t)
		if login == "" || len(t.PK) != 1 {
			continue
		}
		if len(c.keys(ctx, t, login, to)) > 0 {
			return copied, nil
		}
		old := c.keys(ctx, t, login, from)
		if len(old) != 1 {
			continue
		}
		if err := c.copyRow(ctx, t, old[0], map[string]string{login: to}); err != nil {
			return copied, fmt.Errorf("synth: copy the user %s: %w", from, err)
		}
		fresh := c.keys(ctx, t, login, to)
		if len(fresh) != 1 {
			continue
		}
		copied = true
		if sets := roleSets(ctx, cfg, s, t, user); len(sets) > 0 {
			// A role that the database refuses leaves the one of the first user.
			_, _ = cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s WHERE %s=%s", c.d.ident(t.Name),
				strings.Join(sets, ", "), c.d.ident(t.PK[0]), c.d.literal(fresh[0])))
		}
		c.belongings(ctx, t, old[0], fresh[0])
	}
	return copied, nil
}

type cloner struct {
	cfg      Config
	schema   Schema
	d        dialect
	from, to string
}

// loginOf returns the column of t with the login of the first user in one row, or "".
func (c cloner) loginOf(ctx context.Context, t Table) string {
	for _, col := range t.Columns {
		points := slices.ContainsFunc(t.FKs, func(fk FK) bool { return fk.Column == col.Name })
		if isText(col) && !points && len(t.PK) == 1 && len(c.keys(ctx, t, col.Name, c.from)) == 1 {
			return col.Name
		}
	}
	return ""
}

// keys returns the keys of the rows of t with a value in a column, two at most.
func (c cloner) keys(ctx context.Context, t Table, col, value string) []string {
	out, err := c.cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s LIMIT 2", c.d.ident(t.PK[0]),
		c.d.ident(t.Name), c.d.ident(col), c.d.literal(value)))
	if err != nil {
		return nil
	}
	var keys []string
	for _, r := range rows(out) {
		if r[0] != "" {
			keys = append(keys, r[0])
		}
	}
	return keys
}

// belongings copies the rows of the other tables that point only to the user, one for each table. A failure leaves the
// copy without that row: the check of the browser says whether it was needed.
func (c cloner) belongings(ctx context.Context, users Table, old, fresh string) {
	for _, t := range c.schema.Tables {
		if t.Name == users.Name || len(t.PK) != 1 {
			continue
		}
		for _, fk := range t.FKs {
			if fk.RefTable != users.Name || fk.RefColumn != users.PK[0] {
				continue
			}
			if own := c.keys(ctx, t, fk.Column, old); len(own) == 1 {
				_ = c.copyRow(ctx, t, own[0], map[string]string{fk.Column: fresh})
			}
			break
		}
	}
}

// copyRow adds a copy of the row of t with a key, with other values in some columns. The database gives the new key
// when it can; a value that must be unique is left out or takes the new login.
func (c cloner) copyRow(ctx context.Context, t Table, key string, values map[string]string) error {
	var names, exprs []string
	for _, col := range t.Columns {
		value, given := values[col.Name]
		expr := uniqueCopy(c.d, t, col, c.to)
		switch {
		case given:
			expr = c.d.literal(value)
		case isText(col) && expr == c.d.literal(c.to) && !mailColumn.MatchString(col.Name) &&
			!nameColumn.MatchString(col.Name): // the login in it would make its table look like one of users
			expr = c.d.literal(newKey(col, t.Name+"."+col.Name+" "+c.to))
		case col.Name == t.PK[0] && !isText(col) && !strings.EqualFold(col.Type, "uuid"):
			continue
		case col.Name == t.PK[0]:
			expr = c.d.literal(newKey(col, t.Name+" "+c.to))
		}
		names, exprs = append(names, c.d.ident(col.Name)), append(exprs, expr)
	}
	_, err := c.cfg.Runner.Query(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM %s WHERE %s=%s",
		c.d.ident(t.Name), strings.Join(names, ", "), strings.Join(exprs, ", "), c.d.ident(t.Name),
		c.d.ident(t.PK[0]), c.d.literal(key)))
	return err
}

// newKey returns a key for a column that the database does not fill: a UUID, or its first characters when it is short.
func newKey(col Column, of string) string {
	h := sha256.Sum256([]byte("bunji " + of))
	key := fmt.Sprintf("%x-%x-4%03x-8%03x-%x", h[:4], h[4:6], int(h[6]), int(h[7]), h[8:14])
	if col.Len > 0 && col.Len < len(key) {
		key = strings.ReplaceAll(key, "-", "")[:min(col.Len, 32)]
	}
	return key
}
