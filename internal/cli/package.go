package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/camtordev/bunji/internal/config"
	"github.com/camtordev/bunji/internal/execution"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/explore"
	"github.com/camtordev/bunji/internal/ingest"
	"github.com/camtordev/bunji/internal/manifest"
	"github.com/camtordev/bunji/internal/model"
	"github.com/camtordev/bunji/internal/pack"
	"github.com/camtordev/bunji/internal/pipeline"
	"github.com/camtordev/bunji/internal/review"
)

// ErrUnsupportedMethod reports a run whose system was started with the compose file of the project: only systems
// built with Railpack can be packaged in the MVP.
var ErrUnsupportedMethod = errors.New("cli: only systems built with Railpack can be packaged")

// keyPackageSharedMongo is the warning of a package whose sessions share MongoDB.
const keyPackageSharedMongo = "cli.package.shared_mongo"

// keyPackageSharedRedis is the warning of a package whose sessions share Redis.
const keyPackageSharedRedis = "cli.package.shared_redis"

// PackageRequest says where the package goes and how its configuration starts.
type PackageRequest struct {
	// Root is the repository, for .bunji/review.yml and config.yml.
	Root string
	// Out is the package folder; empty is bunji-<version> in the current folder.
	Out string
	// ReplicaImage is the local image of bunji-replica.
	ReplicaImage string
	// Lang is the default language of the replica.
	Lang string
}

// PackageResult is a written package.
type PackageResult struct {
	Dir      string            `json:"dir"`
	Manifest manifest.Manifest `json:"manifest"`
	// Undecided counts the pending review items nobody decided (CA-REV-03.2).
	Undecided int `json:"undecided"`
}

// Packager makes the package of the last run (HU-EMP-01).
type Packager interface {
	Package(ctx context.Context, req PackageRequest) (PackageResult, error)
}

// ReplicaImager returns the local image of bunji-replica, building it when the default one is missing.
type ReplicaImager func(ctx context.Context, ref string) error

// WorkspacePackager is the Packager of the CLI: the artifacts of the most recent run in the user cache.
type WorkspacePackager struct {
	// CacheDir returns the user cache folder; os.UserCacheDir in production.
	CacheDir func() (string, error)
	// ToolVersion goes into the version of the package.
	ToolVersion string
	// Docker exports the images and dumps the database.
	Docker pack.Docker
	// EnsureReplica makes sure the replica image exists; nil only checks it.
	EnsureReplica ReplicaImager
	// EnsureImage pulls an image the package needs when it is missing, such as the socket proxy; nil only checks it.
	EnsureImage ReplicaImager
}

// Package applies the current decisions to the model of the last run and writes the package.
func (p WorkspacePackager) Package(ctx context.Context, req PackageRequest) (PackageResult, error) {
	ws, err := p.workspace(ctx)
	if err != nil {
		return PackageResult{}, err
	}
	src, undecided, err := p.source(ctx, ws, req)
	if err != nil {
		return PackageResult{}, err
	}
	defer func() { _ = os.RemoveAll(src.PublishedDir) }()
	out := req.Out
	if out == "" {
		out = "bunji-" + manifest.Version(src.ProjectSHA, src.ToolVersion)
	}
	if p.EnsureReplica != nil {
		if err := p.EnsureReplica(ctx, src.ReplicaImage); err != nil {
			return PackageResult{}, err
		}
	}
	if src.Sessions != nil && p.EnsureImage != nil {
		if err := p.EnsureImage(ctx, src.Sessions.SocketProxyImage); err != nil {
			return PackageResult{}, err
		}
	}
	m, err := pack.Package(ctx, src, out, p.Docker)
	if err != nil {
		return PackageResult{}, err
	}
	abs, _ := filepath.Abs(out)
	return PackageResult{Dir: abs, Manifest: m, Undecided: undecided}, nil
}

func (p WorkspacePackager) workspace(ctx context.Context) (pipeline.Workspace, error) {
	cacheDir := p.CacheDir
	if cacheDir == nil {
		cacheDir = os.UserCacheDir
	}
	run, err := WorkspaceStatus{CacheDir: cacheDir}.Status(ctx)
	if err != nil {
		return pipeline.Workspace{}, err
	}
	ws, err := pipeline.DefaultWorkspace(cacheDir, run.AnalysisKey)
	if err != nil {
		return pipeline.Workspace{}, fmt.Errorf("cli: workspace of the last run: %w", err)
	}
	return ws, nil
}

// source gathers the artifacts of the run and publishes the model again with the decisions of review.yml, so the
// package holds exactly what the dev reviewed.
func (p WorkspacePackager) source(ctx context.Context, ws pipeline.Workspace, req PackageRequest) (
	pack.Source, int, error) {
	var id ingest.Identity
	if err := readJSONFile(ws.ArtifactPath(ingest.IdentityArtifact()), &id); err != nil {
		return pack.Source{}, 0, missingRun(err)
	}
	sys, err := execution.LoadSystem(ws.ArtifactPath(execution.SystemArtifact()), nil)
	if err != nil {
		return pack.Source{}, 0, missingRun(err)
	}
	rc, err := recipe.Load(ws.ArtifactPath(execution.RecipeArtifact()))
	if err != nil {
		return pack.Source{}, 0, missingRun(err)
	}
	if rc.Method != recipe.MethodRailpack || len(sys.Compose.Files) != 1 {
		return pack.Source{}, 0, &UserError{Key: keyPackageMethod, Err: ErrUnsupportedMethod}
	}
	if _, err := os.Stat(ws.ArtifactPath(modelArtifact(model.ManifestFileName))); err != nil {
		return pack.Source{}, 0, &UserError{Key: keyNoReplica, Err: errNoReplica}
	}
	published, undecided, err := publishAgain(ctx, ws, req.Root, req.Lang)
	if err != nil {
		return pack.Source{}, 0, err
	}
	cfg := loadedConfig(req.Root)
	return pack.Source{
		ProjectSHA: id.SHA, ToolVersion: p.ToolVersion,
		ComposeProject: sys.Compose.Project, ComposeFile: sys.Compose.Files[0],
		ProjectDir: projectDir(sys.Compose.ProjectDir, sys.Compose.Files[0]),
		Database:   database(rc), Mongo: mongoService(rc), PublishedDir: published,
		RecipeFile: ws.ArtifactPath(execution.RecipeArtifact()), ReplicaImage: req.ReplicaImage,
		Deploy: defaultDeploy(req.Lang, cfg.LLM), KeyEnv: keyEnv(cfg.LLM),
		Sessions: sessions(rc, cfg), Components: components(rc),
	}, undecided, nil
}

func missingRun(err error) error {
	return &UserError{Key: keyNoRun, Err: fmt.Errorf("%w: %w", ErrNoData, err)}
}

// projectDir is where compose resolves the relative paths of the run: its project directory, or the folder of
// the compose file.
func projectDir(dir, file string) string {
	if dir != "" {
		return dir
	}
	return filepath.Dir(file)
}

// publishAgain writes the published model to a temporary folder and returns the undecided pending items.
func publishAgain(ctx context.Context, ws pipeline.Workspace, root, lang string) (string, int, error) {
	modelDir := filepath.Dir(ws.ArtifactPath(modelArtifact(model.ManifestFileName)))
	in, err := loadReviewInput(ctx, modelDir, review.Path(root))
	if err != nil {
		return "", 0, err
	}
	extra, err := extraPending(ws.ArtifactPath(explore.ReportArtifact()), ws.ArtifactPath(execution.PendingArtifact()))
	if err != nil {
		return "", 0, err
	}
	applier := review.Applier{Lang: lang}
	pub, rep, err := applier.Apply(*in.model, in.decisions)
	if err != nil {
		return "", 0, err
	}
	items, err := applier.Pending(*in.model, in.decisions, extra)
	if err != nil {
		return "", 0, err
	}
	dir, err := os.MkdirTemp("", "bunji-published-")
	if err != nil {
		return "", 0, fmt.Errorf("cli: temporary folder: %w", err)
	}
	if err := savePublished(ctx, modelDir, dir, &pub, rep.Blocked); err != nil {
		_ = os.RemoveAll(dir)
		return "", 0, err
	}
	return dir, len(review.Undecided(items)), nil
}

func components(rc recipe.Recipe) []string {
	out := make([]string, 0, len(rc.Components))
	for _, c := range rc.Components {
		out = append(out, c.Name)
	}
	return out
}

func database(rc recipe.Recipe) *pack.Database {
	for _, s := range rc.Services {
		if s.Kind == recipe.KindDatabase {
			return &pack.Database{Service: s.Name, Engine: s.Engine}
		}
	}
	return nil
}

// mongoService is the name of the MongoDB service of the system, which has its own data template.
func mongoService(rc recipe.Recipe) string {
	for _, s := range rc.Services {
		if s.Engine == sandbox.EngineMongo {
			return s.Name
		}
	}
	return ""
}

// loadedConfig reads config.yml of the repository for the LLM of the agent; the defaults when there is none.
func loadedConfig(root string) config.Config {
	loaded, err := config.Load(config.Path(root))
	if err != nil {
		return config.Default()
	}
	return loaded.Config
}

func (a *App) packageCommand(lang string) *cobra.Command {
	var req PackageRequest
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "package [path]",
		Short: a.tr.T(lang, keyCmdPrefix+"package"+keyShortSuffix),
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			req.Root, req.Lang = ".", lang
			if len(args) == 1 {
				req.Root = args[0]
			}
			return a.runPackage(cmd.Context(), cmd.OutOrStdout(), lang, req, asJSON)
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&req.Out, "out", "", a.tr.T(lang, keyFlagPackageOut))
	fl.StringVar(&req.ReplicaImage, "replica-image", a.deps.ReplicaImage, a.tr.T(lang, keyFlagReplicaImage))
	fl.BoolVar(&asJSON, jsonFlag, false, a.tr.T(lang, keyFlagJSON))
	return cmd
}

func (a *App) runPackage(ctx context.Context, w io.Writer, lang string, req PackageRequest, asJSON bool) error {
	if a.deps.Packager == nil {
		return &UserError{Key: keyNoRun, Err: ErrNoData}
	}
	res, err := a.deps.Packager.Package(ctx, req)
	if errors.Is(err, pack.ErrNotRunning) {
		return &UserError{Key: keyPackageNotRunning, Args: []any{err.Error()}, Err: err}
	}
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(w, res)
	}
	if res.Undecided > 0 {
		if _, err := fmt.Fprintln(a.deps.Err, a.tr.T(lang, keyPackageUndecided, res.Undecided)); err != nil {
			return fmt.Errorf("cli: write: %w", err)
		}
	}
	var warnings []string
	if pack.SharesMongo(res.Manifest) {
		warnings = append(warnings, keyPackageSharedMongo)
	}
	if pack.SharesRedis(res.Manifest) {
		warnings = append(warnings, keyPackageSharedRedis)
	}
	for _, key := range warnings {
		if _, err := fmt.Fprintln(a.deps.Err, a.tr.T(lang, key)); err != nil {
			return fmt.Errorf("cli: write: %w", err)
		}
	}
	_, err = fmt.Fprintln(w, a.tr.T(lang, keyPackageDone, res.Manifest.Version, res.Dir))
	if err != nil {
		return fmt.Errorf("cli: write: %w", err)
	}
	return nil
}
