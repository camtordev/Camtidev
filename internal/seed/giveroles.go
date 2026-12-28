package seed

import (
	"context"
	"errors"

	"github.com/camtordev/bunji/internal/pipeline"
)

// GiveRoles gives their roles to users that the application created by itself, after this stage: a sign-up gives the
// same permissions to everybody.
func (s *Stage) GiveRoles(ctx context.Context, env pipeline.StageEnv, users []UserRecord) error {
	p, ok := s.seeder.(*Preparer)
	if !ok {
		return nil
	}
	in, err := s.input(ctx, env)
	if err != nil {
		return err
	}
	var rep Report
	if err := readJSON(env.InputPath(ReportArtifact()), &rep); err != nil {
		return err
	}
	rep.Warnings = nil
	for _, u := range users {
		p.giveRole(ctx, in, &rep, u)
	}
	var problems []error
	for _, w := range rep.Warnings {
		problems = append(problems, errors.New(w))
	}
	return errors.Join(problems...)
}
