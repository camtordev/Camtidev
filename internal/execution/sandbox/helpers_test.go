package sandbox_test

import (
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

func railpackRecipe() recipe.Recipe {
	db, _ := sandbox.DatabaseService("mysql")
	return recipe.Recipe{Method: recipe.MethodRailpack, Services: []recipe.Service{db},
		Components: []recipe.Component{{Name: "app", Path: ".", Language: "php", Image: "bunji/p-app:latest",
			Port: 8080}}}
}
