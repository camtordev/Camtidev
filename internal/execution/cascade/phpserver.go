package cascade

import (
	"cmp"
	"context"
	"encoding/json"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/analysis/stack"
	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// Versions of PHP with an official image (sandbox.PHPApache).
var (
	php56 = version{5, 6}
	php71 = version{7, 1}
	php73 = version{7, 3}
	php74 = version{7, 4}
	php82 = version{8, 2}
	php84 = version{8, 4}
)

// firstLaravel8 is the first version of Laravel that runs on the PHP of Railpack: the ones before turn each notice that
// PHP 8 added into an error of the page.
const firstLaravel8 = 8

var (
	// php8Code matches what PHP 7 does not understand or does not have.
	php8Code = regexp.MustCompile(`\bstr_(contains|starts_with|ends_with)\s*\(|\$\w+(->\w+)*\?->|` +
		`(=>?|\(|,|\breturn)\s*match\s*\(|\benum\s+\w+\s*(:\s*\w+\s*)?\{|\b(public|protected|private)\s+readonly\s|` +
		`(?m)^\s*#\[[A-Z\\]`)
	// oldMySQLCode matches the functions of MySQL that PHP 7 removed, and newMySQLCode the ones that replaced them.
	oldMySQLCode = regexp.MustCompile(`(?i)\bmysql_p?connect\s*\(`)
	newMySQLCode = regexp.MustCompile(`(?i)\bmysqli\b|\bmysqli_\w+\s*\(|\bnew\s+\\?PDO\s*\(`)
)

// phpFunctions are the functions and classes that show that a project without composer.json uses an extension.
var phpFunctions = map[string]*regexp.Regexp{
	"gd":      regexp.MustCompile(`(?i)\bimage(create|png|jpeg|copy|string|ttf)\w*\s*\(|\bgetimagesize\s*\(`),
	"zip":     regexp.MustCompile(`\bZipArchive\b`),
	"bcmath":  regexp.MustCompile(`\bbc(add|sub|mul|div|mod|pow|comp)\s*\(`),
	"exif":    regexp.MustCompile(`\bexif_\w+\s*\(`),
	"intl":    regexp.MustCompile(`\b(NumberFormatter|IntlDateFormatter|Collator|Normalizer)\b`),
	"soap":    regexp.MustCompile(`\bSoap(Client|Server)\b`),
	"gettext": regexp.MustCompile(`\bbindtextdomain\s*\(`),
	"pgsql":   regexp.MustCompile(`(?i)\bpg_p?connect\s*\(`),
}

// herokuPHP matches the server that Heroku puts in the project when it builds it: nowhere else is there one.
var herokuPHP = regexp.MustCompile(`^(?:\./)?vendor/bin/heroku-(?:hhvm|php)-`)

// railpackPHP is the command that starts the server of the PHP image of Railpack, which uses the one of the Procfile
// when there is one.
const railpackPHP = "/start-container.sh"

// servePHP chooses the official image of PHP with Apache for the components that the images of Railpack do not serve:
// the projects of pages, written for XAMPP, and the ones for a PHP before 8.
func servePHP(ctx context.Context, rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "php" {
			continue
		}
		dir := filepath.Join(src, filepath.FromSlash(c.Path))
		if c.Command == "" && herokuPHP.MatchString(procfileWeb(dir)) {
			c.Command = railpackPHP
		}
		pages, err := stack.ReadPHPPages(ctx, dir)
		if err != nil || pages.First == "" {
			continue
		}
		packages := composerPackages(dir)
		constraints, _ := phpNeeds(packages)
		root := path.Dir(pages.First)
		switch {
		case c.Framework == "laravel":
			if v, ok := laravelPHP(dir, constraints); ok {
				onApache(c, v, root)
				serveOldPHP(rc, v)
			}
		case c.Framework == "" && servesPages(dir, root, packages[0].Require["php"]):
			if v, ok := pagesVersion(pages, constraints); ok {
				addPageExtensions(c, pages, *rc)
				onApache(c, v, pagesRoot(c, pages))
			}
		}
	}
}

// pagesRoot returns the folder that the server gives to the browser: the one of the first page or, when others have
// their own, the whole project, which then opens at that page.
func pagesRoot(c *recipe.Component, pages *stack.PHPPages) string {
	if !pages.Several {
		return path.Dir(pages.First)
	}
	setVar(&c.BuildEnv, sandbox.PHPHome, pages.First)
	return "."
}

// serveOldPHP makes the MySQL of rc accept a PHP before 7.4, which does not know how the version 8 checks a password.
func serveOldPHP(rc *recipe.Recipe, v version) {
	if v.compare(php74) >= 0 {
		return
	}
	for i, s := range rc.Services {
		rc.Services[i] = sandbox.WithOldClients(s)
	}
}

// firstLaravel72 is the first Laravel that runs on PHP 7.2, which stops the count of nothing in every query of the ones
// before (crud_application).
var firstLaravel72 = version{5, 5}

// fixedFaker is the first Faker that runs on PHP 7.4. Laravel turns into an error what 7.4 warns about in the ones
// before, and nothing can fill the database (super-blog).
var fixedFaker = version{1, 9}

// laravelPHP returns the official image for the Laravel project of dir, or false for the PHP of Railpack.
func laravelPHP(dir string, constraints []string) (version, bool) {
	if laravelMajor(dir) >= firstLaravel8 {
		return version{}, false
	}
	if v := laravelVersion(dir); v.major > 0 && v.compare(firstLaravel72) < 0 && fits(php71, constraints) {
		return php71, true
	}
	if m := minorVersion.FindStringSubmatch(lockedPHP(dir, "fzaninotto/faker")); m != nil &&
		(version{number(m[1]), number(m[2])}).compare(fixedFaker) < 0 && fits(php73, constraints) {
		return php73, true
	}
	return php74, fits(php74, constraints)
}

// lockedPHP returns the version of a package in the composer.lock of dir, or "".
func lockedPHP(dir, name string) string {
	var lock struct {
		Packages    []struct{ Name, Version string } `json:"packages"`
		PackagesDev []struct{ Name, Version string } `json:"packages-dev"`
	}
	if json.Unmarshal([]byte(readFile(dir, "composer.lock")), &lock) != nil {
		return ""
	}
	for _, p := range slices.Concat(lock.Packages, lock.PackagesDev) {
		if p.Name == name {
			return p.Version
		}
	}
	return ""
}

// servesPages reports whether the PHP project at dir, with its first page in the folder root, needs Apache. The server
// of Railpack sends every address to the first page, as a framework in public/ expects; one of those needs Apache only
// when php, the version that it asks for, is older than the images of Railpack, and if it says how in its .htaccess.
func servesPages(dir, root, php string) bool {
	if root == "." || readFile(dir, "composer.json") == "" {
		return true
	}
	_, current := phpVersionFor([]string{cmp.Or(php, "*")})
	return !current && fileExists(filepath.Join(dir, filepath.FromSlash(root), ".htaccess"))
}

func fits(v version, constraints []string) bool {
	return !slices.ContainsFunc(constraints, func(c string) bool { return !v.satisfies(c) })
}

// pagesVersion returns the version of PHP for a project of pages: the one that its code and the author's own dump show,
// or else the last one before 8, whose changes stop much of the older code.
func pagesVersion(pages *stack.PHPPages, constraints []string) (version, bool) {
	best := php74
	switch {
	case pages.Shows(php8Code), strings.HasPrefix(pages.Dumped, "8."):
		best = php82
	case pages.Shows(oldMySQLCode) && !pages.Shows(newMySQLCode),
		// A copy of another version of the project, or a library, does not say what the served one needs.
		pages.ShowsNear(oldMySQLCode) && !pages.ShowsNear(newMySQLCode):
		best = php56
	}
	for _, v := range []version{best, php74, php82, php84, php56} {
		if fits(v, constraints) {
			return v, true
		}
	}
	return version{}, false
}

// onApache runs the component on the official image of v. Railpack still plans the build, for which it needs a version
// that it knows; the locked packages are installed as they are.
func onApache(c *recipe.Component, v version, root string) {
	setVar(&c.BuildEnv, sandbox.PHPApache, v.String())
	if root != "." {
		setVar(&c.BuildEnv, sandbox.PHPRoot, root)
	}
	setVar(&c.BuildEnv, railpackPackages, "php@"+phpVersions[0].String())
	delete(c.BuildEnv, sandbox.ComposerUpdate)
	delete(c.BuildEnv, "COMPOSER_IGNORE_PLATFORM_REQS")
}

// addPageExtensions adds the extensions that the code uses, and both drivers of MySQL.
func addPageExtensions(c *recipe.Component, pages *stack.PHPPages, rc recipe.Recipe) {
	have := strings.FieldsFunc(c.BuildEnv[railpackPHPExtensions], func(r rune) bool { return r == ',' })
	if databaseDriver(rc) == "pdo_mysql" {
		have = append(have, "mysqli", "pdo_mysql")
	}
	for ext, re := range phpFunctions {
		if pages.Shows(re) {
			have = append(have, ext)
		}
	}
	slices.Sort(have)
	if have = slices.Compact(have); len(have) > 0 {
		setVar(&c.BuildEnv, railpackPHPExtensions, strings.Join(have, ","))
	}
}

// firstNumber matches the major version of a constraint or of a release: "^5.8", "v7.30.4".
var firstNumber = regexp.MustCompile(`\d+`)

// laravelMajor returns the major version of the Laravel at dir. It is a new one when nothing says it.
func laravelMajor(dir string) int {
	if v := laravelVersion(dir); v.major > 0 {
		return v.major
	}
	return firstLaravel8
}

// laravelVersion returns the version of the Laravel at dir: the locked one, or the one of composer.json; the zero one
// when neither says it.
func laravelVersion(dir string) version {
	const name = "laravel/framework"
	var own composerPackage
	asked := ""
	if json.Unmarshal([]byte(readFile(dir, "composer.json")), &own) == nil {
		asked = own.Require[name]
	}
	found := cmp.Or(lockedPHP(dir, name), asked)
	if m := minorVersion.FindStringSubmatch(found); m != nil {
		return version{number(m[1]), number(m[2])}
	}
	return version{major: number(firstNumber.FindString(found))}
}
