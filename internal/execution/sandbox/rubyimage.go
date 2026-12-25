package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
)

// RubyImage is the build variable, for Bunji and not for Railpack, of a Ruby component that runs on the official image
// of a version that Railpack cannot install: the versions before 2.4 need an OpenSSL that no system has any more, and
// Rails before 4.2.8 runs with no other. Its value is one of the keys of rubyImages.
const RubyImage = "BUNJI_RUBY_IMAGE"

// rubyImages are the official images, pinned by digest. They bring the compiler and the libraries of the usual gems.
var rubyImages = map[string]string{
	"2.3": "ruby:2.3@sha256:78cc821d95c48621e577b6b0d44c9d509f0f2a4e089b9fd0ca2ae86f274773a8",
}

// stretch is the Debian of those images, which is the one of the oldest PHP.
const stretch = oldestPHP

// miseStep is the step of a plan that installs the languages.
const miseStep = "packages:mise"

// adaptRuby changes in a plan where Ruby comes from, when env asks for an image.
func adaptRuby(plan string, env map[string]string) error {
	if env[RubyImage] == "" {
		return nil
	}
	image, ok := rubyImages[env[RubyImage]]
	if !ok {
		return fmt.Errorf("sandbox: no image of Ruby %s", env[RubyImage])
	}
	data, err := os.ReadFile(plan)
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	text, err := rubyOnImage(string(data), image)
	if err != nil {
		return err
	}
	if err := os.WriteFile(plan, []byte(text), 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}

// rubyOnImage puts the image in place of the ones of Railpack and of the installation of the languages. Node, which
// compiles the scripts of Rails, comes from Debian.
func rubyOnImage(plan, image string) (string, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(plan), &doc); err != nil {
		return "", fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	steps, _ := doc["steps"].([]any)
	doc["steps"] = slices.DeleteFunc(steps, func(s any) bool {
		step, _ := s.(map[string]any)
		withoutPreload(step)
		name, _ := step["name"].(string)
		if strings.HasPrefix(name, "packages:apt:") {
			step["inputs"] = []any{map[string]any{"image": image}}
			step["commands"] = []any{map[string]any{
				"cmd": "sh -c 'apt-get update && apt-get install -y --allow-unauthenticated nodejs'"}}
			useArchiveOf(step, stretch)
			return false
		}
		fromImage(step)
		return name == miseStep
	})
	if deploy, ok := doc["deploy"].(map[string]any); ok {
		withoutPreload(deploy)
		inputs, _ := deploy["inputs"].([]any)
		deploy["inputs"] = slices.DeleteFunc(inputs, isMiseInput)
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", fmt.Errorf("sandbox: encode the build plan: %w", err)
	}
	return string(out), nil
}

func isMiseInput(input any) bool {
	m, _ := input.(map[string]any)
	return m["step"] == miseStep
}

// fromImage makes a step that went on from the installation of the languages go on from the image.
func fromImage(step map[string]any) {
	inputs, _ := step["inputs"].([]any)
	for _, in := range inputs {
		if m, _ := in.(map[string]any); isMiseInput(in) {
			m["step"] = "packages:apt:build"
		}
	}
}

// withoutPreload leaves out the library that Railpack loads before Ruby, which the image does not have.
func withoutPreload(step map[string]any) {
	if vars, ok := step["variables"].(map[string]any); ok {
		delete(vars, "LD_PRELOAD")
	}
}

// useArchiveOf puts before the commands of a step the places of the packages of an old Debian.
func useArchiveOf(step map[string]any, system string) {
	step["assets"] = map[string]any{"bunji-sources.list": archivedDebian[system], "bunji-apt.conf": aptArchive}
	step["commands"] = append([]any{fileCommand("bunji-sources.list", "/etc/apt/sources.list"),
		fileCommand("bunji-apt.conf", "/etc/apt/apt.conf.d/99-bunji")}, commandsOf(step)...)
}
