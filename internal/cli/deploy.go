package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/replica"
)

// Deployer starts a package on this machine and checks it (HU-EMP-02, HU-EMP-05).
type Deployer func(ctx context.Context, opts pack.DeployOptions) (pack.Deployment, error)

// DefaultDeployDir is the deployment folder when --dir is not given.
const DefaultDeployDir = "bunji-deploy"

func (a *App) deployCommand(lang string) *cobra.Command {
	var opts pack.DeployOptions
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "deploy [package]",
		Short: a.tr.T(lang, keyCmdPrefix+"deploy"+keyShortSuffix),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.Package = args[0]
			}
			if (opts.Package == "") == (opts.Rollback == "") {
				err := errors.New("give a package or --rollback, not both")
				return usageError(keyErrorUsage, err, a.tr.T(lang, keyDeployArgs))
			}
			return a.runDeploy(cmd.Context(), cmd.OutOrStdout(), lang, opts, asJSON)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&opts.Root, "dir", DefaultDeployDir, a.tr.T(lang, keyFlagDeployDir))
	fl.StringVar(&opts.Rollback, "rollback", "", a.tr.T(lang, keyFlagRollback))
	fl.BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

func (a *App) runDeploy(ctx context.Context, w io.Writer, lang string, opts pack.DeployOptions, asJSON bool) error {
	deploy := a.deps.Deployer
	if deploy == nil {
		deploy = func(ctx context.Context, o pack.DeployOptions) (pack.Deployment, error) {
			return pack.Deploy(ctx, o, pack.ExecDocker{})
		}
	}
	d, err := deploy(ctx, opts)
	if err != nil {
		return deployError(err)
	}
	if asJSON {
		return writeJSON(w, d)
	}
	if _, err := fmt.Fprintln(w, a.tr.T(lang, keyDeployDone, d.Version, d.Port)); err != nil {
		return fmt.Errorf("cli: write: %w", err)
	}
	if _, err := fmt.Fprintln(w, d.Token); err != nil {
		return fmt.Errorf("cli: write: %w", err)
	}
	return nil
}

// deployError turns the failures the dev can fix into messages that name the component (CA-EMP-02.3).
func deployError(err error) error {
	for _, known := range []error{pack.ErrPortBusy, pack.ErrUnhealthy, pack.ErrNoVersion, manifest.ErrIntegrity,
		manifest.ErrInvalid, replica.ErrInvalidConfig} {
		if errors.Is(err, known) {
			return &UserError{Key: keyDeployFailed, Args: []any{err.Error()}, Err: err}
		}
	}
	return fmt.Errorf("cli: deploy: %w", err)
}
