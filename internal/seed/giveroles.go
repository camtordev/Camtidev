package seed

import (
	"context"
	"errors"

	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/seed/synth"
)

// database returns the source copy and the way to the database that the application uses.
func (s *Stage) database(ctx context.Context, env pipeline.StageEnv) (string, synth.Config, bool, error) {
	in, err := s.input(ctx, env)
	if err != nil {
		return "", synth.Config{}, false, err
	}
	var rep Report
	if err := readJSON(env.InputPath(ReportArtifact()), &rep); err != nil {
		return "", synth.Config{}, false, err
	}
	cfg, ok := filledDatabase(ctx, in, &rep)
	return in.SrcDir, cfg, ok, nil
}

// GiveRoles gives their roles to users that the application or Bunji created after this stage: a sign-up gives the
// same permissions to everybody. Their rows are of Bunji, also when the project brought the others.
func (s *Stage) GiveRoles(ctx context.Context, env pipeline.StageEnv, users []UserRecord) error {
	src, cfg, ok, err := s.database(ctx, env)
	if err != nil || !ok {
		return err
	}
	schema, err := synth.Introspect(ctx, cfg.Runner, cfg.Engine, cfg.Database)
	if err != nil {
		return err
	}
	all := make([]synth.TableReport, 0, len(schema.Tables))
	for _, t := range schema.Tables {
		all = append(all, synth.TableReport{Name: t.Name})
	}
	var problems []error
	for _, u := range users {
		problems = append(problems, synth.GiveRole(ctx, cfg, all,
			synth.User{Login: u.Login, Role: u.Role, Words: roleWords(src), Model: userModel(src)}))
	}
	return errors.Join(problems...)
}

// CloneUser adds the user to as a copy of from, which enters, and reports whether it could. The copy has the password
// of the first one.
func (s *Stage) CloneUser(ctx context.Context, env pipeline.StageEnv, from, to UserRecord) (bool, error) {
	src, cfg, ok, err := s.database(ctx, env)
	if err != nil || !ok {
		return false, err
	}
	return synth.CloneUser(ctx, cfg, from.Login, synth.User{Login: to.Login, Role: to.Role, Words: roleWords(src)})
}

// PlaceUser puts the user to in the tables of accounts where from, which enters, is not, with the password of that one,
// and returns how many it could.
func (s *Stage) PlaceUser(ctx context.Context, env pipeline.StageEnv, from, to UserRecord) (int, error) {
	src, cfg, ok, err := s.database(ctx, env)
	if err != nil || !ok {
		return 0, err
	}
	return synth.PlaceUser(ctx, cfg, from.Login, synth.User{Login: to.Login, Role: to.Role, Words: roleWords(src)})
}

// RoleChanges returns the changes of the database that may give its role to a user that enters without it.
func (s *Stage) RoleChanges(ctx context.Context, env pipeline.StageEnv, u UserRecord) ([]synth.RoleChange, error) {
	src, cfg, ok, err := s.database(ctx, env)
	if err != nil || !ok {
		return nil, err
	}
	return synth.RoleChanges(ctx, cfg, u.Login, synth.User{Login: u.Login, Role: u.Role, Words: roleWords(src),
		Spellings: roleSpellings(src, u.Role)})
}

// ChangeRole writes one of them, or takes it back.
func (s *Stage) ChangeRole(ctx context.Context, env pipeline.StageEnv, r synth.RoleChange, back bool) error {
	_, cfg, ok, err := s.database(ctx, env)
	if err != nil || !ok {
		return err
	}
	return synth.ChangeRole(ctx, cfg, r, back)
}
