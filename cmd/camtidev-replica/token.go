package main

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/spf13/cobra"

	"github.com/camtordev/camtidev/internal/i18n"
	"github.com/camtordev/camtidev/internal/replica"
)

func tokenCommand(tr *i18n.Catalog, e env) *cobra.Command {
	var config, name string
	cmd := &cobra.Command{Use: "token", Short: tr.T(defaultLang, "replica.cmd.token.short")}
	cmd.PersistentFlags().StringVar(&config, "config", "", "deployment configuration (replica.yml)")
	_ = cmd.MarkPersistentFlagRequired("config")
	create := &cobra.Command{Use: "create", Short: tr.T(defaultLang, "replica.cmd.token.create.short"),
		Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			return withAccess(cmd.Context(), config, func(cfg replica.Config, a *replica.Access) error {
				tok, secret, err := a.CreateToken(cmd.Context(), name)
				if err != nil {
					return err
				}
				link := cfg.PublicURL + replica.EnterPath + "?token=" + url.QueryEscape(secret)
				_, err = fmt.Fprintln(e.out, tr.T(cfg.Language, "replica.token.created", tok.ID, link))
				return err
			})
		}}
	create.Flags().StringVar(&name, "name", "", "who the token is for")
	list := &cobra.Command{Use: "list", Short: tr.T(defaultLang, "replica.cmd.token.list.short"), Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withAccess(cmd.Context(), config, func(_ replica.Config, a *replica.Access) error {
				toks, err := a.Tokens(cmd.Context())
				for _, t := range toks {
					state := "active"
					if !t.RevokedAt.IsZero() {
						state = "revoked " + t.RevokedAt.Format(time.RFC3339)
					}
					_, _ = fmt.Fprintf(e.out, "%s\t%s\t%s\t%s\n", t.ID, t.Name, t.CreatedAt.Format(time.RFC3339), state)
				}
				return err
			})
		}}
	revoke := &cobra.Command{Use: "revoke <id>", Short: tr.T(defaultLang, "replica.cmd.token.revoke.short"),
		Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			return withAccess(cmd.Context(), config, func(cfg replica.Config, a *replica.Access) error {
				n, err := a.RevokeToken(cmd.Context(), args[0])
				if err != nil {
					return err
				}
				_, err = fmt.Fprintln(e.out, tr.T(cfg.Language, "replica.token.revoked", args[0], n))
				return err
			})
		}}
	cmd.AddCommand(create, list, revoke)
	return cmd
}

// withAccess opens the state database of the configuration for one command.
func withAccess(ctx context.Context, path string, fn func(replica.Config, *replica.Access) error) error {
	cfg, err := replica.LoadConfig(path)
	if err != nil {
		return err
	}
	a, err := replica.OpenAccess(ctx, cfg.StateDB, nil)
	if err != nil {
		return err
	}
	defer func() { _ = a.Close() }()
	return fn(cfg, a)
}
