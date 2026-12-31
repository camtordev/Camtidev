package cli

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/live"
)

// appOptions are the flags of generate about a system that is already running (ADR-035).
type appOptions struct {
	url, users, login, chrome string
}

func (a *App) appFlags(cmd *cobra.Command, lang string, o *appOptions) {
	cmd.Flags().StringVar(&o.url, "app", "", a.tr.T(lang, keyFlagApp))
	cmd.Flags().StringVar(&o.users, "users", "", a.tr.T(lang, keyFlagUsers))
	cmd.Flags().StringVar(&o.login, "login", "", a.tr.T(lang, keyFlagLogin))
	cmd.Flags().StringVar(&o.chrome, "chrome", "", a.tr.T(lang, keyFlagChrome))
}

// running returns the system that the dev has running, or nil without --app. Its users are the ones of the file of
// --users or, without it, the first of each role of config.yml.
func (o appOptions) running(cfg config.Config) (*RunningApp, error) {
	if o.url == "" {
		return nil, nil
	}
	if u, err := url.Parse(o.url); err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, usageError(keyAppAddress, ErrUsage, o.url)
	}
	app := &RunningApp{URL: o.url, Login: o.login}
	if o.users != "" {
		data, err := os.ReadFile(o.users)
		if err == nil {
			err = json.Unmarshal(data, &app.Users)
		}
		if err != nil {
			// The cause of a bad file can have a piece of it, and it has passwords.
			return nil, usageError(keyAppUsers, fmt.Errorf("%w: file of users", ErrUsage), o.users)
		}
		return app, nil
	}
	for _, r := range cfg.Roles {
		if len(r.Users) > 0 {
			first := r.Users[0]
			app.Users = append(app.Users, live.User{Role: r.Name, User: first.Login, Password: first.Password})
		}
	}
	return app, nil
}
