package ready

import (
	"context"
	"strings"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// Promoter knows what may give another role to a user, and changes it. A Preparer may be one.
type Promoter interface {
	RoleChanges(ctx context.Context, u seed.UserRecord) ([]synth.RoleChange, error)
	ChangeRole(ctx context.Context, r synth.RoleChange, back bool) error
}

// promote looks for the change that opens its pages to a user that enters without the permissions of its role. Each
// one is written and checked with the browser: the one that opens them stays, one that does not is taken back, and a
// mark that does no harm stays, since several may be needed at once.
func (s *session) promote(ctx context.Context) error {
	p, ok := s.task.Data.(Promoter)
	if !ok || s.box == nil {
		return nil
	}
	for _, u := range s.outside() {
		if !s.lacksRole(u.Role) {
			continue
		}
		changes, err := p.RoleChanges(ctx, u)
		if err != nil {
			s.logger.WarnContext(ctx, "the changes of role were not read", "role", u.Role, "error", err)
			continue
		}
		for _, r := range changes {
			if err := s.tryChange(ctx, p, u, r); err != nil {
				return err
			}
			if s.enters(u.Role) {
				break
			}
		}
	}
	return nil
}

func (s *session) tryChange(ctx context.Context, p Promoter, u seed.UserRecord, r synth.RoleChange) error {
	if err := p.ChangeRole(ctx, r, false); err != nil {
		return nil // the database does not allow it
	}
	if err := s.recheck(ctx); err != nil {
		return err
	}
	works := s.enters(u.Role)
	s.logger.InfoContext(ctx, "a change to give a role", "role", u.Role, "table", r.Table, "column", r.Column,
		"value", r.Value, "enters", works)
	if works || r.Flag && s.lacksRole(u.Role) {
		s.out.Commands = append(s.out.Commands, Command{RoleChange: &r, Role: u.Role,
			Why: "Bunji: the role of the user"})
		return nil
	}
	if err := p.ChangeRole(ctx, r, true); err != nil {
		s.logger.WarnContext(ctx, "a change of role was not taken back", "column", r.Column, "error", err)
	}
	return nil
}

func (s *session) enters(role string) bool {
	for _, l := range s.out.Logins {
		if l.Role == role {
			return l.OK
		}
	}
	return false
}

// lacksRole reports whether the user of a role signs in without its permissions.
func (s *session) lacksRole(role string) bool {
	for _, l := range failed(s.out.Logins) {
		if l.Role == role {
			return strings.Contains(l.Error, "without the permissions of its role")
		}
	}
	return false
}

// promoter is the Data of a stage that can change roles.
type promoter interface {
	RoleChanges(ctx context.Context, env pipeline.StageEnv, u seed.UserRecord) ([]synth.RoleChange, error)
	ChangeRole(ctx context.Context, env pipeline.StageEnv, r synth.RoleChange, back bool) error
}

// RoleChanges implements Promoter when the Data can.
func (d envData) RoleChanges(ctx context.Context, u seed.UserRecord) ([]synth.RoleChange, error) {
	if p, ok := d.data.(promoter); ok {
		return p.RoleChanges(ctx, d.env, u)
	}
	return nil, nil
}

// ChangeRole implements Promoter when the Data can.
func (d envData) ChangeRole(ctx context.Context, r synth.RoleChange, back bool) error {
	if p, ok := d.data.(promoter); ok {
		return p.ChangeRole(ctx, d.env, r, back)
	}
	return nil
}
