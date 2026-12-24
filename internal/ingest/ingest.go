package ingest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// IdentityFormatVersion is the format version of Identity as written in source.json.
const IdentityFormatVersion = 1

// Sentinel errors of the package. Callers match them with errors.Is.
var (
	// ErrInvalidSource reports a source without a path or with a malformed reference.
	ErrInvalidSource = errors.New("ingest: invalid source")
	// ErrNotGitRepo reports a path that is not the root of a git repository (CA-CLI-03.4).
	ErrNotGitRepo = errors.New("ingest: not a git repository")
	// ErrUnknownRef reports a commit, branch or tag that does not exist in the repository.
	ErrUnknownRef = errors.New("ingest: unknown reference")
	// ErrGit reports a git command that failed.
	ErrGit = errors.New("ingest: git failed")
	// ErrChanged reports a current state that changed while it was being copied.
	ErrChanged = errors.New("ingest: source changed during ingest")
	// ErrDestination reports a destination that cannot hold the copy.
	ErrDestination = errors.New("ingest: invalid destination")
)

// Mode is how the source is read.
type Mode string

// Input modes of a local repository.
const (
	// ModeCommit reads a commit, branch or tag (CA-CLI-03.1).
	ModeCommit Mode = "commit"
	// ModeWorkingTree reads the current state, with uncommitted and untracked files (CA-CLI-03.2).
	ModeWorkingTree Mode = "working-tree"
)

// Source is what to ingest.
type Source struct {
	// Path is the root of a local git repository. Exclusive with URL.
	Path string
	// URL is a remote repository; it requires Ref. Credentials come from the git helper or SSH of the system and
	// are never read or stored (HU-CLI-02).
	URL string
	// Ref is a commit, branch or tag; empty means the current state.
	Ref string
	// ConfigHash is the canonical hash of config.yml, a component of the key.
	ConfigHash string
	// MaxBytes is the largest repository to copy, in bytes; 0 means no limit (CA-ING-04.2).
	MaxBytes int64
}

// Identity is the identity of one analysis, written in source.json next to the copy.
type Identity struct {
	FormatVersion int    `json:"formatVersion"`
	Key           string `json:"key"`
	RepoID        string `json:"repo"`
	Mode          Mode   `json:"mode"`
	Ref           string `json:"ref,omitempty"`
	SHA           string `json:"sha"`
	ToolVersion   string `json:"toolVersion"`
	ConfigHash    string `json:"configHash"`
	DirtyHash     string `json:"dirtyHash,omitempty"`
	// CommitDate is when the project last changed, in RFC 3339: the date of the last commit up to SHA that changes
	// something besides Bunji's own folder and the texts. It is not part of the key, and empty when it is not known.
	CommitDate string `json:"commitDate,omitempty"`
	// Reproducible is false when the current state has uncommitted changes (CA-ING-03.3).
	Reproducible bool `json:"reproducible"`
}

// Ingestor materializes sources in isolated copies.
type Ingestor interface {
	// Identify computes the identity of src without copying anything.
	Identify(ctx context.Context, src Source) (Identity, error)
	// Materialize copies src into dst, which must be absent or empty, and returns its identity.
	Materialize(ctx context.Context, src Source, dst string) (Identity, error)
}

// Options configures New.
type Options struct {
	// ToolVersion is the bunji version, a component of the key. Required.
	ToolVersion string
	// GitBinary is the git executable; defaults to "git" in PATH.
	GitBinary string
	// ScratchRoot holds the temporary directories of the copy; empty uses a folder next to the destination, so
	// nothing is written outside the workspace (CA-ING-01.3).
	ScratchRoot string
}

// GitIngestor is the Ingestor backed by the git command line.
type GitIngestor struct {
	toolVersion string
	gitBin      string
	scratch     Scratch
}

var _ Ingestor = (*GitIngestor)(nil)

// New returns a GitIngestor. It fails with ErrInvalidSource when the tool version is missing.
func New(opts Options) (*GitIngestor, error) {
	if opts.ToolVersion == "" {
		return nil, fmt.Errorf("%w: tool version is required", ErrInvalidSource)
	}
	if opts.GitBinary == "" {
		opts.GitBinary = "git"
	}
	return &GitIngestor{
		toolVersion: opts.ToolVersion, gitBin: opts.GitBinary, scratch: Scratch{Root: opts.ScratchRoot},
	}, nil
}

// Identify resolves the commit, reads the uncommitted changes in the current state and computes the
// key. It reads the repository and never writes to it.
func (g *GitIngestor) Identify(ctx context.Context, src Source) (Identity, error) {
	if src.URL != "" {
		return g.identifyRemote(ctx, src)
	}
	repo, err := g.open(ctx, src.Path)
	if err != nil {
		return Identity{}, err
	}
	id, _, err := g.identify(ctx, repo, src)
	return id, err
}

// Materialize copies src into dst: the tree of the commit, or the current state without ignored files,
// in both cases without .env files (CA-ING-01.2). Every write stays inside dst (CA-ING-01.3).
func (g *GitIngestor) Materialize(ctx context.Context, src Source, dst string) (Identity, error) {
	if src.URL != "" {
		return g.materializeRemote(ctx, src, dst)
	}
	repo, err := g.open(ctx, src.Path)
	if err != nil {
		return Identity{}, err
	}
	id, changes, err := g.identify(ctx, repo, src)
	if err != nil {
		return Identity{}, err
	}
	j := job{id: id, changes: changes, dst: dst, maxBytes: src.MaxBytes,
		repo: func(context.Context, string) (git, error) { return repo, nil }}
	if err := g.copyInto(ctx, j); err != nil {
		return Identity{}, err
	}
	return id, nil
}

func (g *GitIngestor) identify(ctx context.Context, repo git, src Source) (Identity, []change, error) {
	id := Identity{
		FormatVersion: IdentityFormatVersion, RepoID: NormalizeRepoID(repo.repo), Ref: src.Ref,
		ToolVersion: g.toolVersion, ConfigHash: src.ConfigHash, Mode: ModeCommit,
	}
	var changes []change
	var err error
	if src.Ref == "" {
		id.Mode = ModeWorkingTree
		if id.SHA, err = resolveCommit(ctx, repo, "HEAD"); err != nil {
			return Identity{}, nil, err
		}
		if changes, err = workingChanges(ctx, repo); err != nil {
			return Identity{}, nil, err
		}
	} else if id.SHA, err = resolveCommit(ctx, repo, src.Ref); err != nil {
		return Identity{}, nil, err
	}
	id.CommitDate = commitDate(ctx, repo, id.SHA)
	return withKey(id, changes), changes, nil
}

// ReviewFile is the decisions file of the review (HU-REV-05). Its changes do not change the key: the
// review stage rereads it on every run, so editing a decision does not regenerate the system (HU-REG-03).
const ReviewFile = ".bunji/review.yml"

// withKey completes id with the hash of the uncommitted changes, the reproducible mark and the key:
// any change makes the analysis not reproducible (CA-ING-03.3).
func withKey(id Identity, changes []change) Identity {
	id.DirtyHash = dirtyHash(slices.DeleteFunc(slices.Clone(changes), func(c change) bool {
		return c.path == ReviewFile
	}))
	id.Reproducible = id.DirtyHash == ""
	id.Key = Key(KeyParts{
		RepoID: id.RepoID, SHA: id.SHA, ToolVersion: id.ToolVersion, ConfigHash: id.ConfigHash,
		DirtyHash: id.DirtyHash,
	})
	return id
}

// open checks that path is the root of a git work tree and returns a runner for it. A folder inside a
// repository is rejected, so a parent repository (such as a dotfiles repository in the home folder)
// is never copied by accident.
func (g *GitIngestor) open(ctx context.Context, path string) (git, error) {
	if strings.TrimSpace(path) == "" {
		return git{}, fmt.Errorf("%w: empty path", ErrInvalidSource)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return git{}, fmt.Errorf("%w: %s: %w", ErrNotGitRepo, path, err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return git{}, fmt.Errorf("%w: %s: %w", ErrNotGitRepo, abs, err)
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return git{}, fmt.Errorf("%w: %s is not a folder", ErrNotGitRepo, abs)
	}
	repo := git{bin: g.gitBin, repo: real}
	top, err := repo.line(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return git{}, fmt.Errorf("%w: %s", ErrNotGitRepo, abs)
		}
		return git{}, err
	}
	if top, err = filepath.EvalSymlinks(top); err != nil || top != real {
		return git{}, fmt.Errorf("%w: %s is inside the repository %s; use its root", ErrNotGitRepo, abs, top)
	}
	return repo, nil
}

// resolveCommit returns the SHA of the commit that ref names.
func resolveCommit(ctx context.Context, repo git, ref string) (string, error) {
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n\r") {
		return "", fmt.Errorf("%w: reference %q", ErrInvalidSource, ref)
	}
	sha, err := repo.line(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%w: %q: %w", ErrUnknownRef, ref, err)
	}
	if sha == "" {
		return "", fmt.Errorf("%w: %q", ErrUnknownRef, ref)
	}
	return sha, nil
}

// openDestination creates dst, checks that it is empty and opens it as the root of every write.
func openDestination(dst string) (*os.Root, error) {
	if dst == "" {
		return nil, fmt.Errorf("%w: empty path", ErrDestination)
	}
	if err := os.MkdirAll(dst, 0o750); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDestination, err)
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDestination, err)
	}
	if len(entries) > 0 {
		return nil, fmt.Errorf("%w: %s is not empty", ErrDestination, dst)
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDestination, err)
	}
	return root, nil
}
