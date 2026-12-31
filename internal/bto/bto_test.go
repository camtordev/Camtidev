package bto

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

func sample() *Brain {
	code, app := []Source{{From: "code", Ref: "a.js:1"}}, []Source{{From: "app", Capture: "a.png", Box: []int{1, 2, 3,
		4}}}
	return &Brain{
		Manifest: Manifest{Name: "x", Sources: map[string]bool{"code": true}},
		Captures: map[string][]byte{"a.png": []byte("png")},
		Records: []Record{
			{ID: "role:staff", Kind: "role", Status: App, Src: app, Name: "staff"},
			{ID: "role:admin", Kind: "role", Status: App, Src: app, Name: "admin"},
			{ID: "screen:/a", Kind: "screen", Status: Both, Src: code, Route: "/a"},
			{ID: "screen:/b", Kind: "screen", Status: Code, Src: code, Route: "/b"},
			{ID: "element:/a#link:B", Kind: "element", Status: App, Src: app, Screen: "screen:/a", GoesTo: "screen:/b",
				Roles: []string{"role:admin"}},
			{ID: "field:/b#n", Kind: "field", Status: Code, Src: code, Screen: "screen:/b", Name: "n", Label: "<Ñ>"},
			{ID: "field:/a#z", Kind: "field", Status: Code, Src: code, Screen: "screen:/a", Name: "z"},
		},
	}
}

func TestEncodeDecode(t *testing.T) {
	one, err := Encode(sample())
	if err != nil {
		t.Fatal(err)
	}
	two, _ := Encode(sample())
	if !bytes.Equal(one, two) {
		t.Fatal("the same brain gave different bytes")
	}
	b, err := Decode(one)
	if err != nil {
		t.Fatal(err)
	}
	if p := Validate(b); len(p) != 0 {
		t.Fatalf("problems: %v", p)
	}
	if got := b.ByID()["field:/b#n"].Label; got != "<Ñ>" {
		t.Fatalf("label = %q", got)
	}
	if out := os.Getenv("BTO_SAMPLE"); out != "" {
		if err := os.WriteFile(out, one, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDecodeRejects(t *testing.T) {
	good, _ := Encode(sample())
	flipped := bytes.Clone(good)
	flipped[len(flipped)/2] ^= 0xff
	for name, data := range map[string][]byte{"empty": nil, "text": []byte("hi"), "cut": good[:len(good)/2],
		"flipped": flipped} {
		if _, err := Decode(data); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestValidateFindsProblems(t *testing.T) {
	cases := map[string]func(*Brain){
		"does not exist": func(b *Brain) { b.Records[4].GoesTo = "screen:/no" },
		"repeated":       func(b *Brain) { b.Records = append(b.Records, b.Records[2]) },
		"no source":      func(b *Brain) { b.Records[2].Src = nil },
		"is missing":     func(b *Brain) { b.Captures = nil },
		"unknown status": func(b *Brain) { b.Records[2].Status = "sure" },
	}
	for want, change := range cases {
		b := sample()
		change(b)
		if got := strings.Join(Validate(b), "\n"); !strings.Contains(got, want) {
			t.Errorf("want %q, got %q", want, got)
		}
	}
}

func TestCheckTask(t *testing.T) {
	ids := sample().ByID()
	cases := []struct {
		name, role string
		steps      []string
		ok         bool
	}{
		{"valid", "role:admin", []string{"element:/a#link:B", "field:/b#n"}, true},
		{"empty", "", nil, false},
		{"invented", "", []string{"element:/a#link:Reports"}, false},
		{"jump", "role:admin", []string{"element:/a#link:B", "field:/a#z"}, false},
		{"hidden from the role", "role:staff", []string{"element:/a#link:B"}, false},
	}
	for _, c := range cases {
		task := Record{ID: "task:x", Role: c.role}
		for _, s := range c.steps {
			task.Steps = append(task.Steps, Step{On: s})
		}
		if got := len(CheckTask(ids, task)) == 0; got != c.ok {
			t.Errorf("%s: ok = %v", c.name, got)
		}
	}
}
