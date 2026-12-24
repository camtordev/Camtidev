// Package ingest materializes the code of a project in an isolated copy and computes the identity of
// the analysis (HU-CLI-03, HU-ING-01, HU-ING-03).
//
// A local repository is read in one of two modes: a commit, branch or tag, extracted with
// `git archive`, or the current state, copied from `git ls-files --cached --others
// --exclude-standard` so uncommitted and untracked files are included and ignored ones are not.
// Every git command runs with optional locks disabled and none writes into the repository, so the
// project of the dev never changes (CA-CLI-03.1, CA-ING-01.1). Files named .env or .env.* are never
// copied, except the examples: .env.example, .env.sample, .env.dist and .env.template (CA-ING-01.2,
// D-20), and every write goes through an os.Root opened on the destination, inside the workspace (CA-
// ING-01.3).
//
// The analysis key is the SHA-256 of the repository identity, the commit SHA, the tool version and
// the canonical configuration hash; the current state with changes adds the hash of the modified
// content and is marked as not reproducible (HU-ING-03).
package ingest
