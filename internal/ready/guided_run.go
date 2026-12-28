package ready

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/seed"
)

// guide tries, before the agent, the actions that Bunji writes for the cause of each login that fails, and checks
// with the browser after each one. Only a user who enters counts; an action that changed nothing is not repeated,
// and what changed the data is kept as a Command. The agent is told what was tried.
func (s *session) guide(ctx context.Context) error {
	if err := s.enroll(ctx); err != nil {
		return err
	}
	tried := map[string]bool{}
	for range maxGuided {
		l, c, a, ok := s.nextAction(ctx, tried)
		if !ok {
			break
		}
		tried[l.Role+"\x00"+a.id] = true
		before := slices.Clone(s.out.Users)
		if !s.take(ctx, l, a) {
			continue
		}
		if err := s.recheck(ctx); err != nil {
			return err
		}
		entered := !slices.ContainsFunc(failed(s.out.Logins), func(x explore.Login) bool { return x.Role == l.Role })
		if !entered && strings.HasPrefix(a.id, "page ") {
			s.out.Users = before // the page that was tried is not the one
		}
		s.out.Tried = append(s.out.Tried, Tried{Role: l.Role, Cause: c, Action: a.id, Entered: entered})
		s.logger.InfoContext(ctx, "action of Bunji for a login", "role", l.Role, "cause", c, "action", a.id,
			"entered", entered)
		if !entered {
			s.task.Notes = append(s.task.Notes, fmt.Sprintf("Bunji read the cause of role %s as %s and tried %s: "+
				"the user still does not enter", l.Role, c, a.id))
		}
	}
	return nil
}

// nextAction returns the first action not tried yet for the first login that fails and has one.
func (s *session) nextAction(ctx context.Context, tried map[string]bool) (explore.Login, Cause, action, bool) {
	for _, l := range failed(s.out.Logins) {
		c := s.classify(ctx, l)
		for _, a := range actionsFor(c) {
			if !tried[l.Role+"\x00"+a.id] {
				return l, c, a, true
			}
		}
	}
	return explore.Login{}, "", action{}, false
}

// take does an action and reports whether it could.
func (s *session) take(ctx context.Context, l explore.Login, a action) bool {
	if a.do != nil {
		return a.do(s, ctx, l)
	}
	db := s.task.Database
	if s.box == nil || db == nil || !plainText.MatchString(l.Login) {
		return false
	}
	command := sqlCommand(db.Engine, fmt.Sprintf(a.sql, l.Login), false)
	if _, err := s.box.Exec(ctx, db.Component, nil, "sh", "-c", command); err != nil {
		return false // the table or the column is another one
	}
	s.out.Commands = append(s.out.Commands, Command{Component: db.Component, Command: command,
		Why: "Bunji: " + a.id + " for the role " + l.Role})
	return true
}

// recheck checks the logins without spending the checks of the agent.
func (s *session) recheck(ctx context.Context) error {
	logins, err := s.checker.Check(ctx, s.out.Users)
	if err != nil {
		return fmt.Errorf("ready: check the logins: %w", err)
	}
	s.out.Logins, s.pending = logins, false
	return nil
}

func (s *session) prepareAgain(ctx context.Context, _ explore.Login) bool {
	if s.box == nil || s.task.Data == nil {
		return false
	}
	if _, err := s.task.Data.Prepare(ctx, s.out.Users); err != nil {
		return false
	}
	s.out.Commands = append(s.out.Commands, Command{Prepare: true, Why: "Bunji: prepare the data again"})
	return true
}

func (s *session) restartApp(ctx context.Context, _ explore.Login) bool {
	if s.box == nil || s.task.App == "" {
		return false
	}
	if err := s.box.Restart(ctx, s.task.App); err != nil {
		return false
	}
	s.out.Commands = append(s.out.Commands, Command{Component: s.task.App, Restart: true,
		Why: "Bunji: start the application again"})
	return true
}

// otherPage has the role try to enter at page.
func otherPage(page string) func(*session, context.Context, explore.Login) bool {
	return func(s *session, _ context.Context, l explore.Login) bool {
		i := slices.IndexFunc(s.out.Users, func(u seed.UserRecord) bool { return u.Role == l.Role })
		if i < 0 || strings.TrimRight(s.out.Users[i].Page, "/") == strings.TrimRight(page, "/") ||
			strings.TrimRight(l.Page, "/") == strings.TrimRight(page, "/") {
			return false
		}
		s.out.Users[i].Page = page
		return true
	}
}
