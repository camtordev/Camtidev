package seed

import (
	"context"
	"errors"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed/synth"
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

// CloneUser adds the user to as a copy of from, which enters, and reports whether it could. The copy has the password
// of the first one.
func (s *Stage) CloneUser(ctx context.Context, env pipeline.StageEnv, from, to UserRecord) (bool, error) {
	in, err := s.input(ctx, env)
	if err != nil {
		return false, err
	}
	var rep Report
	if err := readJSON(env.InputPath(ReportArtifact()), &rep); err != nil {
		return false, err
	}
	cfg, ok := filledDatabase(ctx, in, &rep)
	if !ok {
		return false, nil
	}
	return synth.CloneUser(ctx, cfg, from.Login, to.Login)
}
