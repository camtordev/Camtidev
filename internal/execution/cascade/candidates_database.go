package cascade

import (
	"crypto/rand"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// databaseCandidates gives to a build that asks for the address of the database the one that the application gets
// when it starts (E-116): the database of the sandbox, never an invented one. Without a database in the recipe there
// is none.
func databaseCandidates(rc recipe.Recipe, f *sandbox.Failure, c recipe.Component, _ string) []Candidate {
	if f.Stage == sandbox.StageStart || !slices.ContainsFunc(rc.Services, func(s recipe.Service) bool {
		return s.Kind == recipe.KindDatabase
	}) {
		return nil
	}
	var names []string
	for _, re := range missingVariables {
		for _, m := range re.FindAllStringSubmatch(f.Log, -1) {
			_, inBuild := c.BuildEnv[m[1]]
			if databaseVar.MatchString(m[1]) && !inBuild && !slices.Contains(names, m[1]) {
				names = append(names, m[1])
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	required := make([]sandbox.Var, 0, len(names))
	for _, name := range names {
		required = append(required, sandbox.Var{Key: name})
	}
	env, err := sandbox.GenerateEnv(sandbox.EnvInput{Required: required, Language: c.Language, Recipe: rc,
		Port: c.Port}, rand.Reader)
	if err != nil {
		return nil
	}
	x := Candidate{ID: "database:" + strings.Join(names, ","),
		Why: "the build requires " + strings.Join(names, ", ") + "; give the address of the database of the sandbox"}
	for _, name := range names {
		value := env.Vars[name]
		if value == "" {
			return nil // a part of the address that the sandbox does not know
		}
		x.Operations = append(x.Operations, RepairOp{Op: opSetBuildVariable, Component: c.Name, Name: name,
			Value: value})
	}
	return []Candidate{x}
}
