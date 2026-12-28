package synth

import (
	"cmp"
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// RoleChange is a change in what the database says of one user, that may give it another role.
type RoleChange struct {
	Table  string `json:"table"`
	Key    string `json:"key"`
	Column string `json:"column"`
	Value  string `json:"value"`
	Old    string `json:"old"`
	// Flag is set for a mark that is turned on. Several of them may be needed at once, so one that does no harm stays.
	Flag bool `json:"flag,omitempty"`
}

const (
	// maxRoleChanges is how many changes are tried for a user, each one with a check of the browser.
	maxRoleChanges = 14
	// maxKinds is how many different values a column has when they are kinds of something and not data.
	maxKinds = 12
)

// speaksOfRoles matches the columns that are tried first. The others are tried too: only the check decides.
var speaksOfRoles = regexp.MustCompile(`(?i)role|rol\b|admin|staff|super|type|tipo|level|group|perm|authorit|kind`)

// RoleChanges returns the changes that may turn a user into one with another role: each mark that is off, and each
// column with a few kinds of values, in its row and in the ones that belong only to it. The values are the ones that
// the database already has or allows, so nothing has to be known about the application.
func RoleChanges(ctx context.Context, cfg Config, login string, role User) ([]RoleChange, error) {
	s, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return nil, err
	}
	c := cloner{cfg: cfg, schema: s, d: dialect{cfg.Engine}, from: login}
	var out []RoleChange
	for _, t := range s.Tables {
		col := c.loginOf(ctx, t)
		if col == "" {
			continue
		}
		key := c.keys(ctx, t, col, login)[0]
		out = append(out, c.kindsIn(ctx, t, key, role)...)
		for _, o := range s.Tables {
			for _, fk := range o.FKs {
				if o.Name == t.Name || len(o.PK) != 1 || fk.RefTable != t.Name || fk.RefColumn != t.PK[0] {
					continue
				}
				if own := c.keys(ctx, o, fk.Column, key); len(own) == 1 {
					out = append(out, c.kindsIn(ctx, o, own[0], role)...)
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b RoleChange) int { return cmp.Compare(score(b, role), score(a, role)) })
	return out[:min(len(out), maxRoleChanges)], nil
}

// score puts first the columns that speak of roles and the values that name the wanted one.
func score(r RoleChange, u User) int {
	n := 0
	if speaksOfRoles.MatchString(r.Column) {
		n += 2
	}
	if wordOf([]string{r.Value}, u.Role) != "" {
		n += 4
	}
	if r.Flag {
		n++
	}
	return n
}

// kindsIn returns the changes of the row of t with a key.
func (c cloner) kindsIn(ctx context.Context, t Table, key string, u User) []RoleChange {
	var out []RoleChange
	for _, col := range t.Columns {
		if col.Name == t.PK[0] {
			continue
		}
		old, ok := c.value(ctx, t, key, col.Name)
		if !ok {
			continue
		}
		change := RoleChange{Table: t.Name, Key: key, Column: col.Name, Old: old}
		if isFlag(col) {
			if slices.Contains([]string{"0", "f", "false"}, strings.ToLower(old)) {
				change.Flag, change.Value = true, "1"
				if c.cfg.Engine == EnginePostgres && strings.HasPrefix(strings.ToLower(col.Type), "bool") {
					change.Value = "true"
				}
				out = append(out, change)
			}
			continue
		}
		for _, v := range c.kindsOf(ctx, t, col, u) {
			if v != old {
				change.Value = v
				out = append(out, change)
			}
		}
	}
	return out
}

func (c cloner) value(ctx context.Context, t Table, key, col string) (string, bool) {
	out, err := c.cfg.Runner.Query(ctx, fmt.Sprintf("SELECT %s FROM %s WHERE %s=%s", c.d.ident(col),
		c.d.ident(t.Name), c.d.ident(t.PK[0]), c.d.literal(key)))
	if err != nil {
		return "", false
	}
	return strings.TrimRight(out, "\r\n"), true
}

// kindsOf returns the values that a column takes, when they are a few: the ones of its list, the keys of a small table
// that it points to, or the ones that its table has, with the word of the code for the role.
func (c cloner) kindsOf(ctx context.Context, t Table, col Column, u User) []string {
	if len(col.Enum) > 0 {
		return col.Enum
	}
	from, what := t.Name, col.Name
	if i := slices.IndexFunc(t.FKs, func(fk FK) bool { return fk.Column == col.Name }); i >= 0 {
		from, what = t.FKs[i].RefTable, t.FKs[i].RefColumn
	} else if !isText(col) && !strings.Contains(strings.ToLower(col.Type), "int") {
		return nil
	}
	out, err := c.cfg.Runner.Query(ctx, fmt.Sprintf("SELECT DISTINCT %s FROM %s LIMIT %d", c.d.ident(what),
		c.d.ident(from), maxKinds+1))
	if err != nil {
		return nil
	}
	var kinds []string
	for _, r := range rows(out) {
		if r[0] != "" && len(r[0]) <= 40 && !strings.Contains(r[0], "@") {
			kinds = append(kinds, r[0])
		}
	}
	if len(kinds) > maxKinds {
		return nil
	}
	if from == t.Name && isText(col) {
		return withWord(kinds, col, u)
	}
	return kinds
}

// withWord adds the word with which the code writes the role to the values of a column that speaks of roles.
func withWord(kinds []string, col Column, u User) []string {
	v := roleValue(col, u)
	if v == "" || !speaksOfRoles.MatchString(col.Name) || slices.Contains(kinds, v) {
		return kinds
	}
	return append(kinds, v)
}

// ChangeRole writes a change, or takes it back.
func ChangeRole(ctx context.Context, cfg Config, r RoleChange, back bool) error {
	s, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return err
	}
	t, ok := s.Table(r.Table)
	if !ok || len(t.PK) != 1 {
		return fmt.Errorf("synth: no table %s", r.Table)
	}
	d, value := dialect{cfg.Engine}, r.Value
	if back {
		value = r.Old
	}
	_, err = cfg.Runner.Query(ctx, fmt.Sprintf("UPDATE %s SET %s=%s WHERE %s=%s", d.ident(r.Table), d.ident(r.Column),
		d.literal(value), d.ident(t.PK[0]), d.literal(r.Key)))
	if err != nil {
		return fmt.Errorf("synth: change %s.%s: %w", r.Table, r.Column, err)
	}
	return nil
}
