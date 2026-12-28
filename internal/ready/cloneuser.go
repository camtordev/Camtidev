package ready

import (
	"context"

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
		for range 2 {
			if from.Role == to.Role {
				break
			}
			done, err := c.CloneUser(ctx, from, to)
			if err != nil {
				s.logger.WarnContext(ctx, "a user that enters was not copied", "role", to.Role, "error", err)
				break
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
			changed = true
			break
		}
	}
	if !changed {
		return false, nil
	}
	return true, s.recheck(ctx)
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
	if _, err := d.CloneUser(ctx, from, to); err != nil {
		return err
	}
	return d.GiveRoles(ctx, []seed.UserRecord{to})
}
