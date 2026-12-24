package cli

import (
	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// sessions turns on one container and one database per link when the application is a single component
// that the replica can start for each session; a system with a gateway or several components keeps one
// shared session (HU-REP-01, documented in the log of the replica).
func sessions(rc recipe.Recipe, cfg config.Config) *pack.Sessions {
	if len(rc.Components) > 1 || rc.Gateway != nil {
		return nil
	}
	s := &pack.Sessions{SocketProxyImage: pack.SocketProxyImage,
		DBName: sandbox.DBName, DBUser: sandbox.DBUser, DBPassword: sandbox.DBPassword}
	if len(rc.Components) == 1 {
		s.Web, s.WebPort = rc.Components[0].Name, rc.Components[0].Port
	}
	for _, svc := range rc.Services {
		if svc.Kind == recipe.KindDatabase {
			s.DBPort = svc.Port
		}
	}
	for _, r := range cfg.Roles {
		login := replica.RoleLogin{Name: r.Name}
		if len(r.Users) > 0 {
			login.Login, login.Password = r.Users[0].Login, r.Users[0].Password
		}
		s.Roles = append(s.Roles, login)
	}
	if len(s.Roles) > 0 {
		s.DefaultRole = s.Roles[0].Name
	}
	return s
}
