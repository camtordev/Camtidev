package synth

import (
	"context"
)

// PlaceUser puts a user in the tables of accounts where another one, that enters, is not, with the password of that
// one as the application keeps it, and returns how many it could. An application that has a table and a login for each
// kind of person does not know a user of the other kind, and a copy of one is one more of the first kind (WorkHub-AI).
func PlaceUser(ctx context.Context, cfg Config, from string, user User) (int, error) {
	s, err := Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return 0, err
	}
	var others []Table
	c := cloner{cfg: cfg, schema: s, d: dialect{cfg.Engine}, from: from, to: user.Login}
	for _, t := range s.Tables {
		password := column(t, passwordColumn)
		if password == nil || loginColumn(t, user.Login) == nil || len(t.PK) != 1 {
			continue
		}
		login := c.loginOf(ctx, t)
		if login == "" {
			others = append(others, t)
			continue
		}
		if user.Password, err = c.valueOf(ctx, t, password.Name, login); err != nil {
			return 0, err
		}
	}
	if user.Password == "" {
		return 0, nil // the one that enters has its password somewhere else
	}
	placed := 0
	for _, t := range others {
		ok, err := place(ctx, cfg, s, t, user)
		if err != nil {
			return placed, err
		}
		if ok {
			placed++
		}
	}
	return placed, nil
}

// valueOf returns a column of the row of the first user.
func (c cloner) valueOf(ctx context.Context, t Table, col, login string) (string, error) {
	return rowOf(ctx, c.cfg, Table{Name: t.Name, PK: []string{col}}, login, c.from)
}

// place writes a user in t, in its own row when it is there.
func place(ctx context.Context, cfg Config, s Schema, t Table, u User) (bool, error) {
	login, password := loginColumn(t, u.Login), column(t, passwordColumn)
	if !holds(t, *password, u) {
		return false, nil
	}
	id, err := rowOf(ctx, cfg, t, login.Name, u.Login)
	if err != nil {
		return false, err
	}
	if id != "" {
		return true, writeUser(ctx, cfg, s, t, login.Name, password.Name, u, id)
	}
	id, err = addTo(ctx, cfg, s, t, u)
	return id != "", err
}
