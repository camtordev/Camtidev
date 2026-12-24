package cascade

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// nodeReleases are the versions of Node with long support and the day when that support began, the oldest first. The
// last one is the one of Railpack, which is then left to choose. Node 8 is the oldest: npm chooses packages by date,
// and the files that Bunji loads in the applications run, from it on.
var nodeReleases = []nodeRelease{
	{8, "2017-10-31"}, {10, "2018-10-30"}, {12, "2019-10-21"}, {14, "2020-10-27"}, {16, "2021-10-26"},
	{18, "2022-10-25"}, {20, "2023-10-24"}, {22, "2024-10-29"}, {24, "2025-10-28"},
}

// nodeRelease is a version of Node and the day when its long support began.
type nodeRelease struct {
	major int
	since string
}

const (
	oldestNode = 8
	// lastOldOpenSSL is the last version of Node with the OpenSSL that webpack 4 needs.
	lastOldOpenSSL = 16
	// lockWithPackages is the first version of package-lock.json that says what each package asks for; npm reads it
	// from Node 16 on.
	lockWithPackages = 2
)

// majorText returns "8".
func (v version) majorText() string { return strconv.Itoa(v.major) }

// lastMinor stands for the last release of a major version, the one that is installed.
const lastMinor = 999

// chooseNode returns the version of Node for the package of dir, or 0 to leave the one of Railpack: what the project
// asks for, within it the one of the day of its last commit, and never one that its packages do not run with.
func chooseNode(dir string, pkg nodePackage, commit time.Time) int {
	if nodeFile(dir) != "" {
		return 0 // the build reads it, and it wins over any variable
	}
	asked := strings.TrimSpace(pkg.Engines["node"])
	limit := newestNode(dir, pkg)
	if commit.IsZero() && limit == 0 {
		return 0
	}
	chosen := nodeOf(commit, asked, limit)
	switch {
	case chosen == 0 && asked != "" && number(firstNumber.FindString(asked)) < oldestNode:
		return oldestNode // 4.x or 6.x
	case chosen == 0:
		return 0 // an exact version, which the build installs
	}
	if chosen = atLeast(chosen, dir, pkg, asked); chosen == nodeReleases[len(nodeReleases)-1].major {
		return 0
	}
	return chosen
}

// nodeOf returns the last version that the project accepts among the ones with long support on that date and up to a
// limit, or the first one that it accepts when there is none. It is 0 when it accepts no last release of any.
func nodeOf(commit time.Time, asked string, limit int) int {
	chosen := 0
	for _, r := range nodeReleases {
		if asked != "" && !(version{major: r.major, minor: lastMinor}).satisfies(asked) {
			continue
		}
		if chosen > 0 && (r.after(commit) || limit > 0 && r.major > limit) {
			break
		}
		chosen = r.major
	}
	return chosen
}

// after reports whether the long support of the version began after a date, if there is one.
func (r nodeRelease) after(date time.Time) bool {
	since, err := time.Parse(time.DateOnly, r.since)
	return err != nil || !date.IsZero() && since.After(date)
}

// nodeFile returns the version that a file of dir fixes, or "".
func nodeFile(dir string) string {
	for _, name := range []string{".nvmrc", ".node-version"} {
		if v := strings.TrimSpace(readFile(dir, name)); v != "" {
			return v
		}
	}
	for _, name := range []string{".tool-versions", "mise.toml", ".mise.toml"} {
		if m := toolNode.FindStringSubmatch(readFile(dir, name)); m != nil {
			return m[1]
		}
	}
	return ""
}

var toolNode = regexp.MustCompile(`(?m)^\s*(?:nodejs|node)\s*(?:=\s*)?["']?([\w.*/-]+)`)

// choosesNode reports whether the project itself says its version of Node.
func choosesNode(dir string, pkg nodePackage) bool {
	return nodeFile(dir) != "" || pkg.Engines["node"] != ""
}

// newestNode returns the last version of Node that the packages of dir run with, or 0 without a limit.
func newestNode(dir string, pkg nodePackage) int {
	limit := 0
	if oldBundler(pkg) {
		limit = lastOldOpenSSL
	}
	// Also when another package brings it, as laravel-mix did.
	if v := installedVersion(dir, "node-sass", pkg.version("node-sass")); v != "" {
		if n := sassNode(v); limit == 0 || n < limit {
			limit = n
		}
	}
	return limit
}

// sassReleases are the last version of Node with compiled files of each version of node-sass, up to that one.
var sassReleases = []struct {
	until version
	node  int
}{
	{version{4, 8}, 8}, {version{4, 11}, 10}, {version{4, 13}, 12}, {version{5, lastMinor}, 14},
	{version{7, lastMinor}, 16}, {version{8, lastMinor}, 18}, {version{lastMinor, 0}, 20},
}

// sassNode returns the last version of Node with compiled files of a version of node-sass. Its older ones do not
// compile with a newer Node.
func sassNode(asked string) int {
	var v version
	if m := comparator.FindStringSubmatch(asked); m != nil {
		v = version{number(m[2]), number(m[3])}
		if strings.ContainsAny(m[1], "^>") {
			v.minor = lastMinor
		}
	}
	for _, r := range sassReleases {
		if v.compare(r.until) <= 0 {
			return r.node
		}
	}
	return lastOldOpenSSL
}

// lockedPackage is a package of package-lock.json.
type lockedPackage struct {
	Version string  `json:"version"`
	Engines engines `json:"engines"`
}

// npmLockFile is what the cascade reads of a package-lock.json.
type npmLockFile struct {
	LockfileVersion int                      `json:"lockfileVersion"`
	Dependencies    map[string]lockedPackage `json:"dependencies"`
	Packages        map[string]lockedPackage `json:"packages"`
}

func readNpmLock(dir string) npmLockFile {
	var lock npmLockFile
	if json.Unmarshal([]byte(readFile(dir, npmLock)), &lock) != nil {
		return npmLockFile{}
	}
	return lock
}

// yarnLocked matches the version of a package in a yarn.lock, after its name.
const yarnLocked = `(?m)^"?%s@[^\n]*:\n\s+version:? "?([\d.]+)`

// installedVersion returns the version of a package that the lock file of dir fixes, else the one that is asked for.
func installedVersion(dir, name, asked string) string {
	lock := readNpmLock(dir)
	if v := lock.Packages["node_modules/"+name].Version; v != "" {
		return v
	}
	if v := lock.Dependencies[name].Version; v != "" {
		return v
	}
	pattern := strings.Replace(yarnLocked, "%s", regexp.QuoteMeta(name), 1)
	if m := regexp.MustCompile(pattern).FindStringSubmatch(readFile(dir, "yarn.lock")); m != nil {
		return m[1]
	}
	return asked
}

// atLeast raises the chosen version until the direct packages of the lock file run with it, within what the project
// asks for.
func atLeast(chosen int, dir string, pkg nodePackage, asked string) int {
	if packageManager(dir, pkg) != "npm" || !fileExists(filepath.Join(dir, npmLock)) {
		return chosen
	}
	lock := readNpmLock(dir)
	if lock.LockfileVersion < lockWithPackages {
		return chosen
	}
	for _, r := range nodeReleases {
		v := version{major: r.major, minor: lastMinor}
		if r.major < max(chosen, lastOldOpenSSL) || (asked != "" && !v.satisfies(asked)) {
			continue
		}
		if runsWith(v, lock, pkg) {
			return r.major
		}
	}
	return chosen
}

// runsWith reports whether every direct package of the lock file accepts the version v.
func runsWith(v version, lock npmLockFile, pkg nodePackage) bool {
	for _, group := range []map[string]string{pkg.Dependencies, pkg.DevDependencies} {
		for name := range group {
			if asked := lock.Packages["node_modules/"+name].Engines["node"]; asked != "" && !v.satisfies(asked) {
				return false
			}
		}
	}
	return true
}
