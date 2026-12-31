package brainmap

import (
	"slices"
	"testing"

	"github.com/camtordev/bunji/internal/bto"
	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/live"
)

func input() Input {
	name := codemap.Field{Name: "name", Ref: "a.js:3", Rules: []codemap.Rule{{Type: "required", Message: "Name it",
		Ref: "a.js:3"},
		{Type: "maxLength", Value: "80", Ref: "a.js:4"}}}
	return Input{Name: "x",
		Code: &codemap.Map{Routes: []codemap.Route{
			{Method: "GET", Path: "/home", Page: true, Ref: "a.js:1"},
			{Method: "GET", Path: "/items/new", Page: true, Ref: "a.js:2", Fields: []codemap.Field{name}},
			{Method: "GET", Path: "/items/{item}", Page: true, Ref: "a.js:5"},
			{Method: "POST", Path: "/items", Ref: "a.js:6"}, {Method: "GET", Path: "/reports", Page: true,
				Ref: "a.js:7"}}},
		App: &live.Result{Roles: []string{"staff"}, Home: map[string]string{"staff": "/home"},
			Captures: map[string][]byte{"h.png": {1}, "n.png": {1}},
			Access:   map[string]map[string]int{"/home": {"staff": 200}, "/reports": {"staff": 403}},
			Pages: map[string]*live.Page{
				"/home": {Path: "/home", Title: "Home", Capture: "h.png", Elements: []live.Element{
					{Role: "link", Name: "New", GoesTo: "/items/new", Roles: []string{"staff"}, Capture: "h.png"}}},
				"/items/new": {Path: "/items/new", Capture: "n.png",
					Fields: []live.Field{{Name: "name", Required: true, MaxLength: 50, Capture: "n.png"}},
					Elements: []live.Element{{Role: "button", Name: "Save", Submits: "POST /items",
						Fills: []string{"name"}, Roles: []string{"staff"}, Capture: "n.png"}}},
				"/extra": {Path: "/extra", Capture: "h.png"}}}}
}

func TestBuildJoinsTheTwoSources(t *testing.T) {
	b := Build(input())
	if p := bto.Validate(b); len(p) > 0 {
		t.Fatalf("problems: %v", p)
	}
	ids := b.ByID()
	for id, want := range map[string]bto.Status{"screen:/home": bto.Both, "screen:/items/{item}": bto.Code,
		"screen:/extra":         bto.App,
		"field:/items/new#name": bto.Both, "rule:/items/new#name:required": bto.Both,
		"rule:/items/new#name:maxLength": bto.Conflict} {
		if ids[id] == nil || ids[id].Status != want {
			t.Errorf("%s = %+v, want %s", id, ids[id], want)
		}
	}
	if r := ids["rule:/items/new#name:maxLength"]; r.Value != "80" || r.ValueApp != "50" {
		t.Errorf("the conflict lost a value: %+v", r)
	}
	if a := ids["screen:/reports"].Access; a["staff"] != "no" {
		t.Errorf("access = %v", a)
	}
	if s := ids["action:POST /items"].ShownIn; !slices.Equal(s, []string{"screen:/items/new"}) {
		t.Errorf("shown in %v", s)
	}
	if c := b.Manifest.Coverage; c != (bto.Coverage{Screens: 5, Both: 2, OnlyCode: 2, OnlyApp: 1}) {
		t.Errorf("coverage = %+v", c)
	}
}

func TestTasksAreWalked(t *testing.T) {
	task := Build(input()).ByID()["task:/items/new#button:Save"]
	if task == nil {
		t.Fatal("no task")
	}
	want := []bto.Step{{On: "element:/home#link:New"}, {On: "field:/items/new#name"},
		{On: "element:/items/new#button:Save"}}
	if !slices.Equal(task.Steps, want) {
		t.Errorf("steps = %v", task.Steps)
	}
}

func TestBuildWithOneSource(t *testing.T) {
	for _, drop := range []func(*Input){func(i *Input) { i.App = nil }, func(i *Input) { i.Code = nil }} {
		in := input()
		drop(&in)
		if p := bto.Validate(Build(in)); len(p) > 0 {
			t.Errorf("problems: %v", p)
		}
	}
}
