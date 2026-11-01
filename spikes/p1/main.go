// Command p1 is the throwaway Phase 0 prototype: it materializes a project, runs the build cascade
// and reports whether the system came up (docs/spec/08-fase-0-prototipo-p1-primera-tarea-de-claude-code.md).
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"

	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v3"

	"github.com/camtordev/camtidev/spikes/p1/internal/assist"
	"github.com/camtordev/camtidev/spikes/p1/internal/cascade"
	"github.com/camtordev/camtidev/spikes/p1/internal/materialize"
	"github.com/camtordev/camtidev/spikes/p1/internal/railpack"
	"github.com/camtordev/camtidev/spikes/p1/internal/recipe"
	"github.com/camtordev/camtidev/spikes/p1/internal/sandbox"
)

// config is the P1 config.yml. The API key is never stored: only the variable that holds it.
type config struct {
	LLM struct {
		Provider  string `yaml:"provider"`
		Model     string `yaml:"model"`
		FastModel string `yaml:"fast_model"`
		APIKeyEnv string `yaml:"api_key_env"`
		BaseURL   string `yaml:"base_url"`
	} `yaml:"llm"`
	Railpack struct {
		Binary string `yaml:"binary"`
	} `yaml:"railpack"`
	// HostBuildEnv is the opt-in workaround for hosts behind a TLS-inspecting proxy.
	HostBuildEnv struct {
		CABundle string `yaml:"ca_bundle"`
		ProxyEnv string `yaml:"proxy_env"` // name of the variable holding the proxy URL
	} `yaml:"host_build_env"`
	MaxRepairIterations int `yaml:"max_repair_iterations"`
}

type runFlags struct {
	path, url, ref, name, work, answers, configPath string
	interactive, keep                               bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := rootCmd(log).ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

func rootCmd(log *slog.Logger) *cobra.Command {
	root := &cobra.Command{Use: "p1", Short: "Camtidev Phase 0 prototype (throwaway)", SilenceUsage: true}
	var f runFlags
	run := &cobra.Command{
		Use:   "run",
		Short: "Materialize a project, run the cascade and verify health",
		RunE:  func(cmd *cobra.Command, _ []string) error { return runProject(cmd.Context(), log, f) },
	}
	run.Flags().StringVar(&f.path, "path", "", "local git repository")
	run.Flags().StringVar(&f.url, "url", "", "remote git repository")
	run.Flags().StringVar(&f.ref, "ref", "", "commit, branch or tag (empty: current state of --path)")
	run.Flags().StringVar(&f.name, "name", "project", "project name for the report")
	run.Flags().StringVar(&f.work, "work", defaultWork(), "workspace outside the dev repository")
	run.Flags().StringVar(&f.answers, "answers", "", "YAML file with answers for the assisted flow")
	run.Flags().StringVar(&f.configPath, "config", "config.yml", "P1 configuration")
	run.Flags().BoolVar(&f.interactive, "interactive", false, "ask missing answers on the terminal")
	run.Flags().BoolVar(&f.keep, "keep", false, "leave the system running after the check")
	root.AddCommand(run)
	return root
}

func defaultWork() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "camtidev-p1")
}

func runProject(ctx context.Context, log *slog.Logger, f runFlags) error {
	cfg, cfgHash, err := loadConfig(f.configPath)
	if err != nil {
		return err
	}
	src, err := materialize.Materialize(ctx, materialize.Source{URL: f.url, Path: f.path, Ref: f.ref}, f.work, cfgHash)
	if err != nil {
		return fmt.Errorf("materialize: %w", err)
	}
	log.Info("materialized", "dir", src.Dir, "sha", src.SHA, "key", src.Key)
	workDir := filepath.Dir(src.Dir)
	answers, err := assist.LoadAnswers(f.answers)
	if err != nil {
		return err
	}
	c := cascade.Cascade{
		Log:           log,
		Railpack:      railpack.Builder{Binary: cfg.Railpack.Binary, LogDir: workDir, Env: buildEnv(cfg)},
		Repairer:      repairerFor(log, cfg),
		Asker:         &assist.Asker{Known: answers, Interactive: f.interactive, In: os.Stdin, Out: os.Stderr},
		MaxIterations: cfg.MaxRepairIterations,
	}
	if err := c.Railpack.CheckVersion(ctx); err != nil {
		log.Warn("railpack check failed; the Railpack step will fail", "error", err)
	}
	outcome, runErr := c.Run(ctx, src.Dir, workDir, src.Key)
	writeReport(log, workDir, f.name, src, outcome, runErr)
	if outcome.Up && !f.keep {
		if rc, err := recipe.Load(filepath.Join(workDir, "recipe.yml"), lockOrEmpty(src.Dir)); err == nil {
			r := sandbox.Runner{Project: "camtidev-p1-" + src.Key, WorkDir: workDir, SrcDir: src.Dir,
				SeedProxy: c.Railpack.Env.Proxy, SeedCA: c.Railpack.Env.CABundle}
			_ = r.Down(ctx, rc)
		}
	}
	return runErr
}

func buildEnv(cfg config) railpack.BuildEnv {
	e := railpack.BuildEnv{CABundle: cfg.HostBuildEnv.CABundle}
	if cfg.HostBuildEnv.ProxyEnv != "" {
		e.Proxy = os.Getenv(cfg.HostBuildEnv.ProxyEnv)
		e.NoProxy = os.Getenv("NO_PROXY")
	}
	return e
}

func lockOrEmpty(dir string) string {
	h, _ := recipe.LockHash(dir)
	return h
}

func loadConfig(path string) (config, string, error) {
	var cfg config
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, "", fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, "", fmt.Errorf("parse config: %w", err)
	}
	if cfg.LLM.APIKeyEnv == "" {
		return cfg, "", errors.New("config: llm.api_key_env must name the variable that holds the key")
	}
	if cfg.LLM.FastModel == "" {
		cfg.LLM.FastModel = cfg.LLM.Model
	}
	if cfg.MaxRepairIterations == 0 {
		cfg.MaxRepairIterations = 5
	}
	sum := sha256.Sum256(data)
	return cfg, hex.EncodeToString(sum[:]), nil
}

// repairerFor returns the repair agent, or nil when the key variable is empty.
func repairerFor(log *slog.Logger, cfg config) cascade.Repairer {
	if os.Getenv(cfg.LLM.APIKeyEnv) == "" {
		log.Warn("no LLM key; the repair agent is disabled", "variable", cfg.LLM.APIKeyEnv)
		return nil
	}
	log.Warn("repair agent not implemented yet in P1; continuing without it", "provider", cfg.LLM.Provider)
	return nil
}

type report struct {
	Project string             `json:"project"`
	Source  materialize.Result `json:"source"`
	Outcome cascade.Outcome    `json:"outcome"`
	Error   string             `json:"error,omitempty"`
}

func writeReport(log *slog.Logger, workDir, name string, src materialize.Result, out cascade.Outcome, err error) {
	r := report{Project: name, Source: src, Outcome: out}
	if err != nil {
		r.Error = err.Error()
	}
	data, _ := json.MarshalIndent(r, "", "  ")
	path := filepath.Join(workDir, "report.json")
	if werr := os.WriteFile(path, data, 0o644); werr != nil {
		log.Error("write report", "error", werr)
	}
	fmt.Println(string(data))
}
