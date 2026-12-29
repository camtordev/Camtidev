package ready

import (
	"context"
	"slices"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// Cloner adds a user as a copy of another. A Preparer may be one.
type Cloner interface {
	CloneUser(ctx context.Context, from, to seed.UserRecord) (bool, error)
}

// cloneWorking adds the users that do not enter as copies of one that does, with their own role, and reports whether
// it changed anything. The application itself showed that the first one is valid; only the role is left to give.
func (s *session) cloneWorking(ctx context.Context) (bool, error) {
	c, ok := s.task.Data.(Cloner)
	from, works := s.inside()
	if !ok || !works || s.box == nil {
		return false, nil
	}
	changed := false
	for _, to := range s.outside() {
		if s.lacksRole(to.Role) {
			continue // it enters already
		}
		if s.placeBehindItsDoor(ctx, from, to) {
			changed = true
			continue
		}
		if s.placed[to.Role] {
			continue // a copy would only be one more of the other kind
		}
		changed = s.copyOf(ctx, c, from, to) || changed
	}
	if !changed {
		return false, nil
	}
	return true, s.recheck(ctx)
}

// copyOf adds the user of a role as a copy of one that enters, with another login when its own is taken.
func (s *session) copyOf(ctx context.Context, c Cloner, from, to seed.UserRecord) bool {
	for range 2 {
		if from.Role == to.Role {
			return false
		}
		done, err := c.CloneUser(ctx, from, to)
		if err != nil {
			s.logger.WarnContext(ctx, "a user that enters was not copied", "role", to.Role, "error", err)
			return false
		}
		if !done { // the login is taken
			to.Login = otherLogin(to.Login)
			continue
		}
		to.Password = from.Password
		s.setUser(to)
		s.out.Commands = append(s.out.Commands, Command{CloneOf: from.Role, Role: to.Role,
			Why: "Bunji: a copy of the user that enters"})
		s.giveRoles(ctx, []seed.UserRecord{to})
		s.logger.InfoContext(ctx, "a user is a copy of the one that enters", "role", to.Role, "of", from.Role)
		return true
	}
	return false
}

// Placer writes a user in the tables of accounts where another one is not. A Preparer may be one.
type Placer interface {
	PlaceUser(ctx context.Context, from, to seed.UserRecord) (int, error)
}

// closedDoor returns a login form that refused the user of a role and that takes nobody, or "". When there is one, the
// role is the one of that door, and who enters by another is of another kind.
func (s *session) closedDoor(role string) string {
	var refused []string
	for _, l := range s.out.Logins {
		if l.Role == role && !l.OK {
			refused = l.Refused
		}
	}
	for _, door := range refused {
		if !slices.ContainsFunc(s.out.Logins, func(l explore.Login) bool { return l.OK && l.Page == door }) {
			return door
		}
	}
	return ""
}

// placeBehindItsDoor writes the user of a role in the other tables of accounts when a login takes nobody, once for
// each role, and reports whether it could. With only one table of accounts, there is nothing to do.
func (s *session) placeBehindItsDoor(ctx context.Context, from, to seed.UserRecord) bool {
	p, ok := s.task.Data.(Placer)
	door := s.closedDoor(to.Role)
	if !ok || door == "" || s.placed[to.Role] {
		return false
	}
	n, err := p.PlaceUser(ctx, from, to)
	if err != nil {
		s.logger.WarnContext(ctx, "a user was not placed behind its login", "role", to.Role, "error", err)
	}
	if n == 0 {
		return false
	}
	if s.placed == nil {
		s.placed = map[string]bool{}
	}
	s.placed[to.Role] = true
	to.Password = from.Password
	s.setUser(to)
	s.out.Commands = append(s.out.Commands, Command{CloneOf: from.Role, Role: to.Role, Placed: true,
		Why: "Bunji: a login that takes nobody has its own users"})
	s.logger.InfoContext(ctx, "a user is in the other tables of accounts", "role", to.Role, "login", door, "tables", n)
	return true
}

// inside returns a user whose role enters.
func (s *session) inside() (seed.UserRecord, bool) {
	for _, l := range s.out.Logins {
		for _, u := range s.out.Users {
			if l.OK && u.Role == l.Role && u.Login == l.Login {
				return u, true
			}
		}
	}
	return seed.UserRecord{}, false
}

// setUser changes the first user of a role.
func (s *session) setUser(to seed.UserRecord) {
	for i, u := range s.out.Users {
		if u.Role == to.Role {
			s.out.Users[i] = to
			return
		}
	}
}

// CloneUser implements Cloner when the Data can.
func (d envData) CloneUser(ctx context.Context, from, to seed.UserRecord) (bool, error) {
	c, ok := d.data.(interface {
		CloneUser(ctx context.Context, env pipeline.StageEnv, from, to seed.UserRecord) (bool, error)
	})
	if !ok {
		return false, nil
	}
	return c.CloneUser(ctx, d.env, from, to)
}

// PlaceUser implements Placer when the Data can.
func (d envData) PlaceUser(ctx context.Context, from, to seed.UserRecord) (int, error) {
	p, ok := d.data.(interface {
		PlaceUser(ctx context.Context, env pipeline.StageEnv, from, to seed.UserRecord) (int, error)
	})
	if !ok {
		return 0, nil
	}
	return p.PlaceUser(ctx, d.env, from, to)
}

// cloneAgain repeats a copy of the saved report.
func (d envData) cloneAgain(ctx context.Context, c Command, users []seed.UserRecord) error {
	var from, to seed.UserRecord
	for _, u := range users {
		if u.Role == c.CloneOf && from.Role == "" {
			from = u
		}
		if u.Role == c.Role && to.Role == "" {
			to = u
		}
	}
	if c.Placed {
		_, err := d.PlaceUser(ctx, from, to)
		return err
	}
	if _, err := d.CloneUser(ctx, from, to); err != nil {
		return err
	}
	return d.GiveRoles(ctx, []seed.UserRecord{to})
}
