package ready

import (
	"context"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed"
)

// maxEnrolls is how many times the application is used as its first user would: to go through what stands in front of
// its pages, to send the sign-ups, and to send them again with other logins when the first ones were taken.
const maxEnrolls = 3

// Enroller has the application create the users by itself, through its interface. A Checker may be one.
type Enroller interface {
	Enroll(ctx context.Context, users []seed.UserRecord) (explore.Enrolled, error)
}

// RoleGiver gives their roles to users that the application created. A Preparer may be one.
type RoleGiver interface {
	GiveRoles(ctx context.Context, users []seed.UserRecord) error
}

// enroll has the application create the users that do not enter. It comes before any change of its data: a user that
// Bunji writes is a guess, and one that the application writes is valid whatever its tables, its hash or its framework
// are. Only the check of the browser says that it worked.
func (s *session) enroll(ctx context.Context) error {
	e, ok := s.checker.(Enroller)
	if !ok || s.box == nil {
		return nil
	}
	for try := range maxEnrolls {
		more, err := s.enrollOnce(ctx, e, try < maxEnrolls-1)
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	if _, err := s.cloneWorking(ctx); err != nil { // of one that the last sign-up let in
		return err
	}
	return s.promote(ctx)
}

// enrollOnce does it once for the users that do not enter, and reports whether to do it again: after what stood in
// front of the pages is passed, or with other logins when again allows it.
func (s *session) enrollOnce(ctx context.Context, e Enroller, again bool) (bool, error) {
	if _, err := s.cloneWorking(ctx); err != nil {
		return false, err
	}
	users := slices.DeleteFunc(s.outside(), func(u seed.UserRecord) bool { return s.lacksRole(u.Role) })
	if len(users) == 0 {
		return false, nil
	}
	got, err := e.Enroll(ctx, users)
	if err != nil {
		s.logger.WarnContext(ctx, "the application was not used as its first user", "error", err)
		return false, ctx.Err()
	}
	s.logger.InfoContext(ctx, "the application was used as its first user", "gate", got.Gate, "passed", got.Passed,
		"signedUp", got.SignedUp)
	if got.Gate == "" && len(got.SignedUp) == 0 {
		return false, nil
	}
	s.out.Commands = append(s.out.Commands, Command{Enroll: true, Why: "Bunji: the application creates its users"})
	s.giveRoles(ctx, users)
	if err := s.recheck(ctx); err != nil {
		return false, err
	}
	if got.Gate == "" && again {
		s.otherLogins() // an address that is taken, by a row that Bunji or the project wrote, cannot sign up
	}
	return got.Gate == "" || got.Passed, nil
}

func (s *session) giveRoles(ctx context.Context, users []seed.UserRecord) {
	g, ok := s.task.Data.(RoleGiver)
	if !ok {
		return
	}
	if err := g.GiveRoles(ctx, users); err != nil {
		s.logger.WarnContext(ctx, "roles not given to the users of the application", "error", err)
	}
}

// outside returns the users whose role does not enter.
func (s *session) outside() []seed.UserRecord {
	var out []seed.UserRecord
	for _, l := range failed(s.out.Logins) {
		for _, u := range s.out.Users {
			if u.Role == l.Role {
				out = append(out, u)
				break
			}
		}
	}
	return out
}

// otherLogins gives another login to the users that do not enter.
func (s *session) otherLogins() {
	for _, l := range failed(s.out.Logins) {
		if s.lacksRole(l.Role) {
			continue
		}
		for i, u := range s.out.Users {
			if u.Role == l.Role {
				s.out.Users[i].Login = otherLogin(u.Login)
				break
			}
		}
	}
}

func otherLogin(login string) string {
	name, domain, isMail := strings.Cut(login, "@")
	if isMail {
		return name + ".demo@" + domain
	}
	return name + "demo"
}

// Enroll implements Enroller when the LoginCheck can.
func (c envCheck) Enroll(ctx context.Context, users []seed.UserRecord) (explore.Enrolled, error) {
	e, ok := c.LoginCheck.(interface {
		Enroll(context.Context, pipeline.StageEnv, []seed.UserRecord) (explore.Enrolled, error)
	})
	if !ok {
		return explore.Enrolled{}, nil
	}
	return e.Enroll(ctx, c.env, users)
}

// GiveRoles implements RoleGiver when the Data can.
func (d envData) GiveRoles(ctx context.Context, users []seed.UserRecord) error {
	g, ok := d.data.(interface {
		GiveRoles(context.Context, pipeline.StageEnv, []seed.UserRecord) error
	})
	if !ok {
		return nil
	}
	return g.GiveRoles(ctx, d.env, users)
}
