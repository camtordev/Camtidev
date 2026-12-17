package replica

import (
	"github.com/camtordev/bunji/internal/agent"
	"github.com/camtordev/bunji/internal/model"
)

// pageConfig is what the widget needs on a page: texts, the demo banner, the notice of the
// screen and the integrations that are simulated or unavailable (HU-REP-07).
type pageConfig struct {
	Lang string `json:"lang"`
	API  string `json:"api"`
	// Track is where the widget reports the page while it follows a guide (HU-AGE-02).
	Track        string              `json:"track,omitempty"`
	Banner       string              `json:"banner"`
	Notice       *screenNotice       `json:"notice,omitempty"`
	Integrations []integrationNotice `json:"integrations,omitempty"`
	// Session holds the paths of the reset and the role change when each link has its own session.
	Session *sessionPaths     `json:"session,omitempty"`
	Texts   map[string]string `json:"texts"`
}

// sessionPaths are the endpoints the widget calls to reset the session or change its role (HU-REP-03, 04).
type sessionPaths struct {
	Reset string `json:"reset"`
	Roles string `json:"roles"`
	Role  string `json:"role"`
}

// screenNotice is the warning or in-development message of the dev for a screen (CA-REP-07.3).
type screenNotice struct {
	Kind    string `json:"kind"`
	Label   string `json:"label"`
	Message string `json:"message,omitempty"`
}

// integrationNotice is shown when the client uses an integration that is not real (CA-REP-07.2).
type integrationNotice struct {
	Host    string `json:"host"`
	Message string `json:"message"`
}

// noteKind is the notice of a visible screen that carries a message of the dev (HU-REV-04).
const noteKind = "note"

// widgetTexts are the keys of the texts the widget shows, sent translated with every page.
func widgetTexts() []string {
	return []string{"widget.close", "widget.done", "widget.error", "widget.minimize", "widget.next",
		"widget.not_found", "widget.open", "widget.placeholder", "widget.select", "widget.selected",
		"widget.send", "widget.step", "widget.title", "widget.reset", "widget.role", "widget.resume"}
}

func (s *Server) pageConfig(path string) pageConfig {
	lang := s.opts.Config.Language
	tr := s.deps.Translator
	cfg := pageConfig{Lang: lang, API: s.opts.Config.BasePath() + AskPath, Banner: tr.T(lang, "replica.banner"),
		Texts: map[string]string{}}
	if _, ok := s.deps.Agent.(agent.Tracker); ok {
		cfg.Track = s.opts.Config.BasePath() + StatePath
	}
	for _, k := range widgetTexts() {
		cfg.Texts[k] = tr.T(lang, k)
	}
	if s.deps.Sessions != nil {
		base := s.opts.Config.BasePath()
		cfg.Session = &sessionPaths{
			Reset: base + SessionResetPath, Roles: base + RolesPath, Role: base + SessionRolePath,
		}
	}
	if scr, ok := agent.MatchScreen(s.opts.Model, path); ok {
		switch scr.Visibility {
		case model.VisibilityWarning:
			cfg.Notice = &screenNotice{Kind: string(scr.Visibility), Label: tr.T(lang, "replica.screen.warning"),
				Message: scr.DevMessage[lang]}
		case model.VisibilityInDevelopment:
			cfg.Notice = &screenNotice{Kind: string(scr.Visibility), Label: tr.T(lang, "replica.screen.in_development"),
				Message: scr.DevMessage[lang]}
		default:
			if msg := scr.DevMessage[lang]; msg != "" {
				cfg.Notice = &screenNotice{Kind: noteKind, Label: tr.T(lang, "replica.screen.note"), Message: msg}
			}
		}
	}
	for _, in := range s.opts.Model.Integrations {
		switch {
		case !in.Available:
			cfg.Integrations = append(cfg.Integrations, integrationNotice{Host: in.Host,
				Message: tr.T(lang, "replica.integration.unavailable", in.Host)})
		case in.Simulated:
			cfg.Integrations = append(cfg.Integrations, integrationNotice{Host: in.Host,
				Message: tr.T(lang, "replica.integration.simulated", in.Host)})
		}
	}
	return cfg
}
