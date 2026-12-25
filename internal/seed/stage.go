package seed

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/pipeline"
)

// Names of the stage and its artifacts.
const (
	// StageName is the pipeline stage that prepares the data.
	StageName = "seed"
	// ReportFile is the report of the stage.
	ReportFile = "report.json"
	// SchemaFile is the schema of the sandbox database after the migrations (CA-DAT-01.1).
	SchemaFile = "schema.json"
	// UsersFile lists the test users and their credentials.
	UsersFile = "users.json"
	// MappingFile is the column mapping of the generator, to save in the recipe (column_mapping).
	MappingFile = "column-mapping.json"
)

// UsersArtifact is users.json, with the credentials of the test users.
func UsersArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: UsersFile, FormatVersion: 1}
}

// ReportArtifact is report.json, with what could not be prepared.
func ReportArtifact() pipeline.ArtifactRef {
	return pipeline.ArtifactRef{Stage: StageName, Name: ReportFile, FormatVersion: 1}
}

// StageOptions configure NewStage.
type StageOptions struct {
	// Commands are the seed commands of config.yml.
	Commands []string
	// Roles are the roles of config.yml.
	Roles []Role
	// Asker answers questions; nil means non-interactive.
	Asker execution.Asker
	// Synthetic, when set, generates data for the tables the seeders left empty; Mapping is filled from the recipe.
	Synthetic *Synthetic
	// Tolerant lets the run go on when the data could not be prepared: the report says why, and the next stage has an
	// agent that may solve it (D-25).
	Tolerant bool
}

// Stage is the pipeline stage that prepares the data of the running system.
type Stage struct {
	seeder Seeder
	opts   StageOptions
}

var (
	_ pipeline.Stage   = (*Stage)(nil)
	_ pipeline.Reviver = (*Stage)(nil)
)

// NewStage returns the seed stage.
func NewStage(seeder Seeder, opts StageOptions) *Stage { return &Stage{seeder: seeder, opts: opts} }

// Name returns StageName.
func (s *Stage) Name() string { return StageName }

// Inputs returns the source copy, the running system and the recipe.
func (s *Stage) Inputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{ingest.SourceArtifact(), execution.SystemArtifact(), execution.RecipeArtifact()}
}

// Outputs returns report.json and users.json.
func (s *Stage) Outputs() []pipeline.ArtifactRef {
	return []pipeline.ArtifactRef{
		{Stage: StageName, Name: ReportFile, FormatVersion: 1},
		{Stage: StageName, Name: UsersFile, FormatVersion: 1},
		{Stage: StageName, Name: SchemaFile, FormatVersion: 1},
		{Stage: StageName, Name: MappingFile, FormatVersion: 1},
	}
}

// Run prepares the data and writes the report and the users.
func (s *Stage) Run(ctx context.Context, env pipeline.StageEnv) error {
	in, err := s.input(ctx, env)
	if err != nil {
		return err
	}
	rep, runErr := s.seeder.Prepare(ctx, in)
	if rep != nil && runErr != nil && s.opts.Tolerant && ctx.Err() == nil {
		env.Logger.WarnContext(ctx, "the data was not prepared, going on without it", "error", runErr)
		rep.Warnings = append(rep.Warnings, "data not prepared: "+runErr.Error())
		rep.Users, runErr = withDeclared(rep.Users, in.Roles), nil
	}
	if rep != nil {
		err = errors.Join(writeJSON(env.OutputPath(ReportFile), rep), writeJSON(env.OutputPath(UsersFile), rep.Users),
			writeSchema(env.OutputPath(SchemaFile), rep.Schema), writeJSON(env.OutputPath(MappingFile), mappingOf(rep)))
	}
	return errors.Join(runErr, err)
}

// withDeclared adds the users of config.yml that were not reached before the failure; one without a password cannot be
// one, since nobody would know it.
func withDeclared(users []UserRecord, roles []Role) []UserRecord {
	for _, r := range roles {
		for _, u := range r.Users {
			if u.Password != "" && !slices.ContainsFunc(users, func(x UserRecord) bool {
				return x.Role == r.Name && x.Login == u.Login
			}) {
				users = append(users, UserRecord{Role: r.Name, Login: u.Login, Password: u.Password})
			}
		}
	}
	return users
}

// Again prepares the data once more for the same users, after something that stopped it was solved.
func (s *Stage) Again(ctx context.Context, env pipeline.StageEnv, users []UserRecord) (*Report, error) {
	in, err := s.input(ctx, env)
	if err != nil {
		return nil, err
	}
	in.Roles = withPasswords(in.Roles, users)
	return s.seeder.Prepare(ctx, in)
}

// Revive prepares the data again in a revived system, whose database starts empty: without it a resumed run explored
// a system with no records and no test users. It repeats the saved credentials and column mapping, so the artifacts,
// which it leaves alone, stay true.
func (s *Stage) Revive(ctx context.Context, env pipeline.StageEnv) error {
	in, err := s.input(ctx, env)
	if err != nil {
		return err
	}
	var users []UserRecord
	mapping := map[string]string{}
	if err := errors.Join(readJSON(env.OutputPath(UsersFile), &users),
		readJSON(env.OutputPath(MappingFile), &mapping)); err != nil {
		return err
	}
	in.Roles = withPasswords(in.Roles, users)
	if in.Synthetic != nil {
		in.Synthetic.Mapping = mapping
	}
	if _, err = s.seeder.Prepare(ctx, in); err != nil && s.opts.Tolerant {
		return ctx.Err() // it failed the first time too, and the next stage solves it again
	}
	return err
}

// input reads the running system and the recipe.
func (s *Stage) input(ctx context.Context, env pipeline.StageEnv) (Input, error) {
	sys, err := execution.LoadSystem(env.InputPath(execution.SystemArtifact()), nil)
	if err != nil {
		return Input{}, err
	}
	rc, err := recipe.Load(env.InputPath(execution.RecipeArtifact()))
	if err != nil {
		return Input{}, err
	}
	db, reason := runningDatabase(ctx, sys, rc)
	if reason != "" && env.Logger != nil {
		env.Logger.WarnContext(ctx, "the database of the project gets no data", "reason", reason)
	}
	return Input{System: sys, SrcDir: env.InputPath(ingest.SourceArtifact()),
		Database: db, Web: webOf(sys), Synthetic: s.synthetic(rc),
		Commands: s.opts.Commands, Roles: s.opts.Roles, Answers: rc.Answers, Asker: s.opts.Asker}, nil
}

// withPasswords returns roles with the generated passwords of the saved users.
func withPasswords(roles []Role, saved []UserRecord) []Role {
	out := make([]Role, 0, len(roles))
	for _, r := range roles {
		r.Users = slices.Clone(r.Users)
		for i, u := range r.Users {
			for _, rec := range saved {
				if u.Password == "" && rec.Role == r.Name && rec.Login == u.Login {
					r.Users[i].Password = rec.Password
				}
			}
		}
		out = append(out, r)
	}
	return out
}

// writeSchema writes schema.json; without a schema it is an empty list of tables.
func writeSchema(path string, s *Schema) error {
	if s == nil {
		s = &Schema{Tables: []Table{}}
	}
	return writeJSON(path, s)
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("seed: read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("seed: decode %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("seed: encode: %w", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("seed: write %s: %w", path, err)
	}
	return nil
}

// synthetic returns the generator options with the column mapping saved in the recipe.
func (s *Stage) synthetic(rc recipe.Recipe) *Synthetic {
	if s.opts.Synthetic == nil {
		return nil
	}
	syn := *s.opts.Synthetic
	syn.Mapping = rc.ColumnMapping
	return &syn
}

// mappingOf is the mapping the generator ended with; empty when it did not run.
func mappingOf(rep *Report) map[string]string {
	if rep.Synthetic == nil || rep.Synthetic.Mapping == nil {
		return map[string]string{}
	}
	return rep.Synthetic.Mapping
}
