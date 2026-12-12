package ingest

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Errors of remote repositories (CA-CLI-02.4, CA-CLI-02.5). Callers match them with errors.Is.
var (
	// ErrNetwork reports a remote that cannot be reached.
	ErrNetwork = errors.New("ingest: remote unreachable")
	// ErrAuth reports a remote that rejected the credentials of the system, or had none.
	ErrAuth = errors.New("ingest: authentication failed")
	// ErrRefNotFound reports a commit, branch or tag that the remote does not have; the message names it.
	ErrRefNotFound = errors.New("ingest: reference not found in the remote")
)

// Fragments of the stderr of git, by failure class. Authentication goes first: a rejected login also
// mentions the connection.
var (
	authSignals = []string{"authentication failed", "permission denied", "could not read username",
		"could not read password", "terminal prompts disabled", "returned error: 401", "returned error: 403",
		"requested url returned error: 401", "requested url returned error: 403", "publickey"}
	networkSignals = []string{"could not resolve host", "connection refused", "failed to connect",
		"timed out", "network is unreachable", "no route to host", "connection reset", "unable to access"}
	refSignals = []string{"not our ref", "unadvertised object", "couldn't find remote ref", "no such remote ref",
		"bad object", "not a valid object name", "did not match any"}
)

// userinfo matches the credentials of a URL, to take them out of any message.
var userinfo = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://)[^/@\s]*@`)

// redact removes the credentials of every URL in text.
func redact(text string) string { return userinfo.ReplaceAllString(text, "$1") }

// classifyRemote labels a failed git command by its stderr: authentication, network or missing reference.
// ref names the reference for the last class. Anything else stays an ErrGit. The message never carries the
// credentials of the URL.
func classifyRemote(err error, ref string) error {
	if err == nil {
		return nil
	}
	clean := errors.New(redact(err.Error()))
	text := strings.ToLower(clean.Error())
	switch {
	case containsAny(text, authSignals):
		return fmt.Errorf("%w: %w", ErrAuth, clean)
	case containsAny(text, networkSignals):
		return fmt.Errorf("%w: %w", ErrNetwork, clean)
	case containsAny(text, refSignals):
		return fmt.Errorf("%w: %q: %w", ErrRefNotFound, ref, clean)
	}
	return clean
}

func containsAny(text string, signals []string) bool {
	for _, s := range signals {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}
