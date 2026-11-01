package sandbox_test

import (
	"github.com/camtordev/camtidev/internal/execution/recipe"
	"github.com/camtordev/camtidev/internal/execution/sandbox"
)

func railpackRecipe() recipe.Recipe {
	db, _ := sandbox.DatabaseService("mysql")
	return recipe.Recipe{Method: recipe.MethodRailpack, Services: []recipe.Service{db},
		Components: []recipe.Component{{Name: "app", Path: ".", Language: "php", Image: "camtidev/p-app:latest",
			Port: 8080}}}
}
