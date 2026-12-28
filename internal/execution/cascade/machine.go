package cascade

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// ErrMachine reports a failure of the machine that runs the sandbox, not of the project: no change of the recipe and no
// answer of the dev repairs it, so the cascade stops without repairs and without the model (E-98).
var ErrMachine = errors.New("cascade: the machine failed, not the project")

// Kinds of a MachineError.
const (
	// MachineDisk is a full disk.
	MachineDisk = "disk"
	// MachineNetwork is a network that does not answer while something is downloaded.
	MachineNetwork = "network"
	// MachineLimit is a limit of downloads of a registry.
	MachineLimit = "limit"
)

// MachineError is a failure of the machine, with the line of the log that shows it.
type MachineError struct {
	// Kind is MachineDisk, MachineNetwork or MachineLimit.
	Kind string
	// Line is the line of the log that shows it.
	Line string
	// Failure is the failed build or start.
	Failure *sandbox.Failure
}

// Error returns the kind and the line.
func (e *MachineError) Error() string {
	return fmt.Sprintf("%v: %s: %s", ErrMachine, e.Kind, e.Line)
}

// Unwrap returns ErrMachine and the failure.
func (e *MachineError) Unwrap() []error { return []error{ErrMachine, e.Failure} }

var (
	// diskFull matches a disk without space, in the words of the kernel, of npm and of Windows.
	diskFull = regexp.MustCompile(`(?i)no space left on device|\bENOSPC\b|disk quota exceeded|` +
		`not enough space on the disk`)
	// fileWatchers is the ENOSPC of the watchers of files: a limit of the system that a development server reaches,
	// which another start command avoids. It is no full disk.
	fileWatchers = regexp.MustCompile(`(?i)file watchers`)
	// downloadLimit matches a registry that refuses more downloads for a while.
	downloadLimit = regexp.MustCompile(`(?i)\btoomanyrequests\b|429 Too Many Requests|rate limit exceeded|` +
		`pull rate limit|secondary rate limit`)
	// noNetwork matches a name that does not resolve or a network that cannot be reached.
	noNetwork = regexp.MustCompile(`(?i)Temporary failure in name resolution|Could not resolve host|` +
		`getaddrinfo EAI_AGAIN|Network is unreachable|No route to host|TLS handshake timeout|` +
		`dial tcp [^\n]*: (?:i/o timeout|lookup [^\n]*: no such host)`)
	// serviceName matches a host without a dot that does not resolve, as the database of the project, which a build
	// may look for: that is the project, not the network of the machine.
	serviceName = regexp.MustCompile(`(?i)(?:EAI_AGAIN|\blookup|resolve host:?) ["']?[\w-]+(?:["':\s]|$)`)
	// goesOn matches a warning after which the tool tries again, except the last attempt of pip.
	goesOn      = regexp.MustCompile(`(?i)\bwarn(?:ing)?\b|\bretry(?:ing)?\b`)
	lastAttempt = regexp.MustCompile(`Retry\(total=0\b`)
	// slowNetwork matches a connection cut or out of time, which counts only next to a download.
	slowNetwork = regexp.MustCompile(`(?i)\bETIMEDOUT\b|\bECONNRESET\b|Connection timed out|Read timed out|` +
		`Failed to establish a new connection`)
	// downloading matches a line about a download: the tools that install packages and the pull of an image.
	downloading = regexp.MustCompile(`(?i)\b(?:npm|yarn|pnpm|pip|uv|gem|bundler?|composer|maven|mvn|gradle|apt|mise|` +
		`registry|install\w*|download\w*|fetch\w*|pull\w*|HTTPSConnectionPool|Error response from daemon|` +
		`unable to access)\b|\bRetry\(`)
)

// machineFailure returns the failure of the machine behind f, when its log shows one. Inside the closed sandbox the
// application has no network by design, so in the start only the pull of an image counts as a failure of the network.
func machineFailure(f *sandbox.Failure) (*MachineError, bool) {
	text := f.Log
	if f.Err != nil {
		text += "\n" + f.Err.Error()
	}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if goesOn.MatchString(line) && !lastAttempt.MatchString(line) {
			continue
		}
		if kind := machineKind(f.Stage, line); kind != "" {
			return &MachineError{Kind: kind, Line: line, Failure: f}, true
		}
	}
	return nil, false
}

// machineKind returns the kind of failure of the machine that one line of the log shows, or "".
func machineKind(stage, line string) string {
	switch {
	case diskFull.MatchString(line) && !fileWatchers.MatchString(line):
		return MachineDisk
	case downloadLimit.MatchString(line):
		return MachineLimit
	}
	if stage == sandbox.StageStart && !strings.Contains(strings.ToLower(line), "pull") &&
		!strings.Contains(line, "Error response from daemon") {
		return ""
	}
	if (noNetwork.MatchString(line) && !serviceName.MatchString(line) || slowNetwork.MatchString(line)) &&
		downloading.MatchString(line) {
		return MachineNetwork
	}
	return ""
}

// onMachine returns err as a *MachineError when it is a failure whose log shows that the machine failed.
func onMachine(err error) error {
	var f *sandbox.Failure
	if !errors.As(err, &f) {
		return err
	}
	if m, ok := machineFailure(f); ok {
		return m
	}
	return err
}
