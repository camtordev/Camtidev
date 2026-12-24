package stack

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/analysis"
)

var composeFiles = []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}

// containers lists the compose files of the root and the devcontainer; a devcontainer that points to a compose
// file is reported as that file.
func containers(s *scan) []analysis.Container {
	out := []analysis.Container{}
	for _, f := range composeFiles {
		if s.has(f) {
			out = append(out, analysis.Container{Kind: "compose", File: f})
		}
	}
	const dc = ".devcontainer/devcontainer.json"
	if s.has(dc) {
		file := dc
		if f := devcontainerCompose(s.read(dc)); f != "" {
			file = path.Join(".devcontainer", f)
		}
		out = append(out, analysis.Container{Kind: "devcontainer", File: file})
	}
	return out
}

func devcontainerCompose(data []byte) string {
	var dc struct {
		DockerComposeFile any `json:"dockerComposeFile"`
	}
	if json.Unmarshal(data, &dc) != nil {
		return ""
	}
	s, _ := dc.DockerComposeFile.(string)
	return s
}

var mailVar = regexp.MustCompile(`(?m)^(MAIL_HOST|MAIL_MAILER|SMTP_HOST|EMAIL_HOST)=`)

func mailConfigured(s *scan) bool { return envExampleHas(s, mailVar) }

// loginVar matches the variables of .env.example that configure a login provider.
var loginVar = regexp.MustCompile(`(?m)^(OIDC_[A-Z_]+|OAUTH_ISSUER|JWT_ISSUER_URI|` +
	`(GOOGLE|GITHUB|MICROSOFT|AZURE_AD)_CLIENT_ID|SPRING_SECURITY_OAUTH2_CLIENT_[A-Z_]+)=`)

// storageVar matches the variables of .env.example that configure an S3 compatible storage.
var storageVar = regexp.MustCompile(`(?m)^(AWS_BUCKET|S3_BUCKET|AWS_ENDPOINT|AWS_URL|AWS_ENDPOINT_URL(_S3)?|` +
	`S3_ENDPOINT|MINIO_ENDPOINT)=`)

// loginLibrary matches the libraries that sign in with a provider of the simulators, in a manifest of the project.
var loginLibrary = regexp.MustCompile(`passport-(google|github|azure|microsoft)|` +
	`omniauth-(google|github|microsoft|azure)|laravel/socialite|spring-boot-starter-oauth2-client|` +
	`"(openid-client|express-openid-connect)"`)

// loginManifests are the manifests where loginLibrary is looked for.
var loginManifests = []string{"package.json", "Gemfile", "composer.json", "pom.xml", "build.gradle", "build.gradle.kts"}

// loginConfigured reports whether the project signs in with a provider: .env.example names its variables or a manifest
// its library, since many projects document the variables only in their README (storybooks).
func loginConfigured(s *scan) bool {
	return envExampleHas(s, loginVar) || slices.ContainsFunc(s.files, func(rel string) bool {
		return slices.Contains(loginManifests, path.Base(rel)) && loginLibrary.Match(s.read(rel))
	})
}

func storageConfigured(s *scan) bool { return envExampleHas(s, storageVar) }

// envExampleHas reports whether any .env.example of the project has a line that re matches.
func envExampleHas(s *scan, re *regexp.Regexp) bool {
	for _, rel := range s.files {
		if path.Base(rel) == ".env.example" && re.Match(s.read(rel)) {
			return true
		}
	}
	return false
}

var sourceExt = []string{".js", ".mjs", ".ts", ".php", ".py", ".java"}

func isSource(rel string) bool {
	return slices.Contains(sourceExt, path.Ext(rel)) && !strings.HasSuffix(rel, ".d.ts")
}

// localDefault matches `process.env.X ?? "http://localhost:3030/..."` and similar fallbacks (RP-15).
var localDefault = regexp.MustCompile(
	`(?:process\.env\.|env\(\s*['"]|getenv\(\s*['"]|environ\.get\(\s*['"])([A-Z][A-Z0-9_]*)['"]?\s*\)?\s*` +
		`(?:\?\?|\|\||,)\s*['"]((?:https?|redis|amqp)://(?:localhost|127\.0\.0\.1):\d+[^'"]*)['"]`)

func serviceHints(s *scan) []analysis.ServiceHint {
	out := []analysis.ServiceHint{}
	for _, rel := range s.files {
		if !isSource(rel) {
			continue
		}
		for _, m := range localDefault.FindAllSubmatch(s.read(rel), -1) {
			out = append(out, analysis.ServiceHint{Variable: string(m[1]), Default: string(m[2]), File: rel})
		}
	}
	return out
}

// envPort matches `process.env.PORT ?? 3000`.
var envPort = regexp.MustCompile(`process\.env\.PORT\s*(?:\?\?|\|\|)\s*['"]?(\d{2,5})`)

// assignNodePorts gives a Node backend the port its code falls back to when PORT is not set (RP-21).
func assignNodePorts(s *scan, comps []analysis.Component) {
	for i, c := range comps {
		if c.Kind != analysis.KindBackend || (c.Language != "javascript" && c.Language != "typescript") {
			continue
		}
		for _, rel := range s.files {
			if !isSource(rel) || !inside(c.Path, rel) {
				continue
			}
			if m := envPort.FindSubmatch(s.read(rel)); m != nil {
				if p, err := strconv.Atoi(string(m[1])); err == nil {
					comps[i].Port = p
					break
				}
			}
		}
	}
}

func inside(dir, rel string) bool {
	return dir == "." || strings.HasPrefix(rel, dir+"/")
}
