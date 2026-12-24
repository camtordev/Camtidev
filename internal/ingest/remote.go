package ingest

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var (
	fullSHA = regexp.MustCompile(`^[0-9a-f]{40}$`)
	scpLike = regexp.MustCompile(`^(?:([^@/:]+)@)?([^:/]+):(.+)$`)
)

// NormalizeRepoURL returns the identity of a remote repository: lower-case scheme and host, no credentials, no
// trailing slash or .git. Two spellings of one repository give one key, and a password never reaches a key,
// a file or a message (CA-CLI-02.3).
func NormalizeRepoURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		if m := scpLike.FindStringSubmatch(raw); m != nil { // git@host:path
			raw = "ssh://" + m[2] + "/" + strings.TrimPrefix(m[3], "/")
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return redact(raw)
	}
	u.User = nil
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.RawQuery, u.Fragment = "", ""
	u.Path = strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git")
	return u.String()
}

// validateRemote checks the source of a remote repository: it needs a reference and no local path.
func validateRemote(src Source) error {
	switch {
	case src.Path != "":
		return fmt.Errorf("%w: a URL and a path are exclusive", ErrInvalidSource)
	case strings.TrimSpace(src.Ref) == "":
		return fmt.Errorf("%w: a remote repository needs a commit, branch or tag", ErrInvalidSource)
	case strings.HasPrefix(src.Ref, "-") || strings.ContainsAny(src.Ref, "\x00\n\r "):
		return fmt.Errorf("%w: reference %q", ErrInvalidSource, src.Ref)
	case strings.HasPrefix(src.URL, "-") || strings.ContainsAny(src.URL, "\x00\n\r "):
		return fmt.Errorf("%w: URL", ErrInvalidSource)
	}
	return nil
}

// identifyRemote resolves the reference of the remote with `git ls-remote`, without fetching anything.
func (g *GitIngestor) identifyRemote(ctx context.Context, src Source) (Identity, error) {
	if err := validateRemote(src); err != nil {
		return Identity{}, err
	}
	sha, err := g.resolveRemote(ctx, src.URL, src.Ref)
	if err != nil {
		return Identity{}, err
	}
	id := Identity{
		FormatVersion: IdentityFormatVersion, RepoID: NormalizeRepoURL(src.URL), Ref: src.Ref, SHA: sha,
		ToolVersion: g.toolVersion, ConfigHash: src.ConfigHash, Mode: ModeCommit,
	}
	return withKey(id, nil), nil
}

// resolveRemote returns the commit of ref: the ref itself when it is a full SHA, otherwise the branch or tag
// that `git ls-remote` finds. An annotated tag resolves to the commit it points to.
func (g *GitIngestor) resolveRemote(ctx context.Context, url, ref string) (string, error) {
	if fullSHA.MatchString(strings.ToLower(ref)) {
		return strings.ToLower(ref), nil
	}
	out, err := git{bin: g.gitBin}.output(ctx, "ls-remote", "--", url, ref, "refs/heads/"+ref, "refs/tags/"+ref,
		"refs/tags/"+ref+"^{}")
	if err != nil {
		return "", classifyRemote(err, ref)
	}
	if sha := pickRef(string(out), ref); sha != "" {
		return sha, nil
	}
	return "", fmt.Errorf("%w: %q", ErrRefNotFound, ref)
}

// pickRef chooses among the lines of ls-remote: the branch, then the peeled tag, then the tag, then a ref
// spelled exactly as asked (such as HEAD). Lines of other refs that merely end alike are ignored.
func pickRef(out, ref string) string {
	found := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if sha, name, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			found[name] = sha
		}
	}
	for _, name := range []string{"refs/heads/" + ref, "refs/tags/" + ref + "^{}", "refs/tags/" + ref, ref} {
		if sha := found[name]; sha != "" {
			return sha
		}
	}
	return ""
}

// materializeRemote fetches the commit into the scratch directory and copies it like a local commit.
func (g *GitIngestor) materializeRemote(ctx context.Context, src Source, dst string) (Identity, error) {
	id, err := g.identifyRemote(ctx, src)
	if err != nil {
		return Identity{}, err
	}
	j := job{id: id, dst: dst, maxBytes: src.MaxBytes,
		repo: func(ctx context.Context, scratch string) (git, error) {
			repo, err := g.fetchCommit(ctx, src.URL, src.Ref, id.SHA, scratch)
			if err == nil { // only now is there a commit to read
				id.CommitDate = commitDate(ctx, repo, id.SHA)
			}
			return repo, err
		}}
	if err := g.copyInto(ctx, j); err != nil {
		return Identity{}, err
	}
	return id, nil
}

// fetchCommit downloads sha into a new repository under scratch: only that commit when the server allows asking
// for a SHA, the whole repository otherwise.
func (g *GitIngestor) fetchCommit(ctx context.Context, url, ref, sha, scratch string) (git, error) {
	dir := scratch + "/fetch"
	if _, err := (git{bin: g.gitBin}).output(ctx, "init", "--quiet", dir); err != nil {
		return git{}, err
	}
	repo := git{bin: g.gitBin, repo: dir}
	if _, err := repo.output(ctx, "remote", "add", "origin", url); err != nil {
		return git{}, err
	}
	if _, err := repo.output(ctx, "fetch", "--quiet", "--depth", "1", "origin", sha); err != nil {
		if _, full := repo.output(ctx, "fetch", "--quiet", "origin"); full != nil {
			return git{}, classifyRemote(full, ref)
		}
	}
	if _, err := repo.output(ctx, "cat-file", "-e", sha+"^{commit}"); err != nil {
		return git{}, fmt.Errorf("%w: %q", ErrRefNotFound, ref)
	}
	return repo, nil
}
