package cascade

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

var (
	// hashFailure is what webpack 4 says with the OpenSSL of a newer Node.
	hashFailure = regexp.MustCompile(`ERR_OSSL_EVP_UNSUPPORTED|error:0308010C`)
	// peerConflict is what npm says when two packages ask for different versions of a third one.
	peerConflict = regexp.MustCompile(`npm (?:ERR!|error) code ERESOLVE`)
	// brokenLock matches a package-lock.json that cannot be read, or whose versions or files are not there any more.
	brokenLock = regexp.MustCompile(`npm (?:ERR!|error) code (?:EJSONPARSE|EINTEGRITY|ETARGET|E404|EINVALIDTAGNAME)`)
	// tooEarly matches a package that asks for a version that came out after the day of the last commit.
	tooEarly = regexp.MustCompile(`No matching version found for .* with a date before|npm (?:ERR!|error) code ETARGET`)
	// oldYarnLock and oldPnpmLock match a lock file that does not follow its package.json.
	oldYarnLock = regexp.MustCompile(`Your lockfile needs to be updated`)
	oldBunLock  = regexp.MustCompile(`lockfile had changes, but lockfile is frozen`)
	oldPnpmLock = regexp.MustCompile(`ERR_PNPM_(?:OUTDATED_LOCKFILE|LOCKFILE_CONFIG_MISMATCH|LOCKFILE_BREAKING_CHANGE)`)
	// nativeFailure matches a native module that does not compile, and gypPython the ones where the reason is that its
	// tool, gyp, does not run with the Python of the image.
	nativeFailure = regexp.MustCompile(`gyp ERR!|Node Sass does not yet support your current environment`)
	gypPython     = regexp.MustCompile(
		`No module named 'distutils'|invalid mode: 'rU'|open\(build_file_path, 'rU'\)|has no attribute 'MutableSet'`)
	// installScript matches a package whose own script failed while npm installed it.
	installScript = regexp.MustCompile(`npm (?:ERR!|error) (?:Failed at the \S+ (?:pre|post)?install script|` +
		`command (?:failed|sh -c))`)
	// otherPlatform matches a package for another system among the ones of the project, which npm refuses to skip.
	otherPlatform = regexp.MustCompile(`npm (?:ERR!|error) code EBADPLATFORM`)
	// needsNewerNode matches the errors of code that is newer than its Node.
	needsNewerNode = regexp.MustCompile(`SyntaxError: Unexpected (?:token|identifier|reserved word)|` +
		`ERR_REQUIRE_ESM|ERR_UNKNOWN_BUILTIN_MODULE|Cannot find module '(?:node:|fs/promises|util/types)|` +
		`ReferenceError: (?:fetch|structuredClone|globalThis|AbortController) is not defined|` +
		`requires a peer of node|(?i:requires node(?:\.js)? (?:version )?[>v\d])`)
)

// npmForce makes npm install a package of another system, that nothing loads here, instead of stopping.
const npmForce = "NPM_CONFIG_FORCE"

// gypTools is the Python that every version of gyp of these years runs with. It is one more tool of the build.
const gypTools = "python@3.9"

// adjustNode corrects in the components of Node what the failure says without a doubt, each thing once, and reports
// whether it changed anything.
func (c Cascade) adjustNode(ctx context.Context, src string, rc *recipe.Recipe, f *sandbox.Failure) bool {
	for i := range rc.Components {
		x := &rc.Components[i]
		if x.Name != f.Component || !usesNode(*x) {
			continue
		}
		dir := filepath.Join(src, filepath.FromSlash(x.Path))
		pkg, ok := readPackage(dir)
		if !ok || answered(*rc, x.Name) {
			return false
		}
		done := fixNode(x, dir, pkg, f)
		if done == "" && installParents(x, src, dir, pkg, f.Log) {
			done = "the packages that a folder above has"
		}
		if done == "" && installForgotten(x, pkg, f.Log) {
			done = "a package that no manifest names"
		}
		if done == "" && f.Stage == sandbox.StageBuild && startAsAuthor(x, pkg, f.Log) {
			done = "the server that the author uses, without the build"
		}
		if done != "" {
			c.logger().InfoContext(ctx, "adjusting the build of Node", "component", x.Name, "change", done)
			return true
		}
	}
	return false
}

// fixNode applies the first correction that the failure asks for and is not there yet, and returns what it did.
func fixNode(c *recipe.Component, dir string, pkg nodePackage, f *sandbox.Failure) string {
	log := f.Log
	if needsNewerNode.MatchString(log) && c.BuildEnv[runtimeVars["node"]] != "" {
		delete(c.BuildEnv, runtimeVars["node"])
		if oldBundler(pkg) {
			setVar(&c.BuildEnv, nodeOptionsVar, legacyOpenSSL)
		}
		return "the current Node"
	}
	if f.Stage != sandbox.StageBuild {
		if f.Stage == sandbox.StageStart && createTablesFirst(c, dir, pkg, log) {
			return "the tables of Prisma before the server"
		}
		return ""
	}
	if buildWithoutLint(c, pkg, log) {
		return "without the rules of style"
	}
	if buildWithoutTypes(c, pkg, log) {
		return "without the check of the types"
	}
	if prerenderFailure.MatchString(log) && compileNext(c, pkg) {
		return "the pages of Next.js are written when they are asked for"
	}
	if done := fixNative(c, log); done != "" {
		return done
	}
	return fixPackages(c, packageManager(dir, pkg), log, hasNpmLock(dir))
}

// fixNative corrects what fails when something is compiled or run while the packages are installed.
func fixNative(c *recipe.Component, log string) string {
	switch {
	case hashFailure.MatchString(log) && c.BuildEnv[nodeOptionsVar] == "":
		setVar(&c.BuildEnv, nodeOptionsVar, legacyOpenSSL)
		return "the old algorithms of OpenSSL"
	case gypPython.MatchString(log) && c.BuildEnv[railpackPackages] == "":
		setVar(&c.BuildEnv, railpackPackages, gypTools)
		return "a Python for the native modules"
	case nativeFailure.MatchString(log) && olderNode(c):
		return "an older Node for the native modules"
	case compilesAssets(*c) && (nativeFailure.MatchString(log) || installScript.MatchString(log)) && withoutScripts(c):
		return "packages without their scripts"
	}
	return ""
}

// fixPackages changes how a package manager installs, and returns what it did.
func fixPackages(c *recipe.Component, manager, log string, locked bool) string {
	command, done := "", ""
	switch {
	case otherPlatform.MatchString(log) && c.BuildEnv[npmForce] == "":
		setVar(&c.BuildEnv, npmForce, "true")
		return "without the packages of other systems"
	case manager == "npm":
		return fixNpm(c, log, locked)
	case manager == "yarn" && oldYarnLock.MatchString(log):
		command, done = "yarn install", "a new yarn.lock"
	case manager == "pnpm" && oldPnpmLock.MatchString(log):
		command, done = "pnpm install --no-frozen-lockfile", "a new pnpm-lock.yaml"
	case manager == "bun" && oldBunLock.MatchString(log):
		command, done = "bun install", "a new bun.lock"
	}
	if command == "" || c.BuildEnv[railpackInstallCmd] != "" {
		return ""
	}
	setVar(&c.BuildEnv, railpackInstallCmd, command)
	return done
}

const (
	legacyPeers = " --legacy-peer-deps"
	withoutLock = "rm -f " + npmLock + " npm-shrinkwrap.json && "
)

var beforeOption = regexp.MustCompile(` --before=\S+`)

// fixNpm changes the command that installs the packages with npm.
func fixNpm(c *recipe.Component, log string, locked bool) string {
	command := c.BuildEnv[railpackNpmInstall]
	if command == "" {
		command = npmInstall
	}
	done := ""
	switch {
	case peerConflict.MatchString(log) && !strings.Contains(command, legacyPeers):
		command, done = strings.ReplaceAll(command, npmInstall, npmInstall+legacyPeers), "packages with other peers"
	case brokenLock.MatchString(log) && locked && !strings.Contains(command, withoutLock):
		inner := strings.TrimSuffix(strings.TrimPrefix(command, "sh -c '"), "'")
		command, done = "sh -c '"+withoutLock+inner+"'", "without the lock file"
	case tooEarly.MatchString(log) && beforeOption.MatchString(command):
		command, done = beforeOption.ReplaceAllString(command, ""), "the packages of today"
	default:
		return ""
	}
	setVar(&c.BuildEnv, railpackNpmInstall, command)
	return done
}

// ignoreScripts installs the packages without running anything of them.
const ignoreScripts = " --ignore-scripts"

// withoutScripts installs the packages of a system that only compiles its styles with Node without running their own
// scripts: no version of Node that can be installed may
// build some of them (node-sass 3 in crud_application), and others ask a question that nobody answers in a build
// (semantic-ui in myStay). It is the last thing to try, and reports whether it was not there yet.
func withoutScripts(c *recipe.Component) bool {
	command := c.BuildEnv[railpackNpmInstall]
	if command == "" {
		command = npmInstall
	}
	if strings.Contains(command, ignoreScripts) || !strings.Contains(command, npmInstall) {
		return false
	}
	setVar(&c.BuildEnv, railpackNpmInstall, strings.ReplaceAll(command, npmInstall, npmInstall+ignoreScripts))
	return true
}

// olderNode goes back to the previous version with long support, and reports whether there is one.
func olderNode(c *recipe.Component) bool {
	name := runtimeVars["node"]
	current := number(c.BuildEnv[name])
	if current == 0 {
		return false
	}
	i := slices.IndexFunc(nodeReleases, func(r nodeRelease) bool { return r.major == current })
	if i <= 0 {
		return false
	}
	setVar(&c.BuildEnv, name, version{major: nodeReleases[i-1].major}.majorText())
	return true
}
