package cascade

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// What a build or a start does not find on the system.
var (
	missingHeader = regexp.MustCompile(`([\w/+.-]+\.h): No such file or directory`)
	missingLinked = regexp.MustCompile(`cannot find -l([\w+.-]+)`)
	missingShared = regexp.MustCompile(`(lib[\w+-]+?)(?:-[\d.]+)?\.so(?:\.\d+)*: cannot open shared object file`)
	// graphicsCard matches the libraries of a graphics card, which are only missed as a warning.
	graphicsCard   = regexp.MustCompile(`^lib(?:cu(?:da|dnn|blas|fft|solver|sparse)|nv|tensorrt)`)
	missingPkgConf = regexp.MustCompile(`No package '([\w+.-]+)' found|Package '?([\w+.-]+)'?,? ` +
		`(?:required by '[^']*', )?(?:was )?not found`)
	missingProgramAt = []*regexp.Regexp{
		regexp.MustCompile(`(?m)(?:^|\s)(?:/bin/)?(?:sh|bash|/usr/bin/env): (?:\d+: )?(?:line \d+: )?([\w.+-]+): ` +
			`(?:command )?not found`),
		regexp.MustCompile(`exec: "([\w.+-]+)": executable file not found`),
		regexp.MustCompile(`spawn ([\w.+-]+) ENOENT`),
		regexp.MustCompile(`([\w.+-]+) executable not found|\b([\w.+-]+_config) not found`),
	}
)

// knownHeaders and headerFolders give the package of a header file; the others follow the name of their library.
var (
	knownHeaders = map[string]string{"ffi.h": "libffi-dev", "zlib.h": "zlib1g-dev", "Python.h": "python3-dev",
		"libpq-fe.h": "libpq-dev", "pg_config.h": "libpq-dev", "mysql.h": "default-libmysqlclient-dev",
		"jpeglib.h": "libjpeg-dev", "png.h": "libpng-dev", "yaml.h": "libyaml-dev", "gmp.h": "libgmp-dev",
		"magic.h": "libmagic-dev", "cairo.h": "libcairo2-dev", "sql.h": "unixodbc-dev", "sqlite3.h": "libsqlite3-dev",
		"lber.h": "libldap2-dev", "ldap.h": "libldap2-dev", "krb5.h": "libkrb5-dev", "bzlib.h": "libbz2-dev",
		"lzma.h": "liblzma-dev", "ft2build.h": "libfreetype-dev", "gdal.h": "libgdal-dev", "geos_c.h": "libgeos-dev",
		"proj.h": "libproj-dev", "xmlsec.h": "libxmlsec1-dev", "zbar.h": "libzbar-dev", "readline.h": "libreadline-dev"}
	headerFolders = map[string]string{"openssl": "libssl-dev", "libxml": "libxml2-dev", "libxslt": "libxslt1-dev",
		"curl": "libcurl4-openssl-dev", "mysql": "default-libmysqlclient-dev", "sasl": "libsasl2-dev",
		"readline": "libreadline-dev", "uuid": "uuid-dev", "unicode": "libicu-dev", "gssapi": "libkrb5-dev",
		"postgresql": "libpq-dev", "freetype2": "libfreetype-dev", "glib-2.0": "libglib2.0-dev",
		"MagickWand": "libmagickwand-dev", "ImageMagick-6": "libmagickwand-dev", "ImageMagick-7": "libmagickwand-dev",
		"webp": "libwebp-dev", "event2": "libevent-dev", "sodium": "libsodium-dev"}
	// knownPrograms give the package of a program; an unknown one is offered by its own name, except in Node, where
	// it is a package of npm.
	knownPrograms = map[string]string{"pg_config": "libpq-dev", "mysql_config": "default-libmysqlclient-dev",
		"mariadb_config": "libmariadb-dev", "convert": "imagemagick", "magick": "imagemagick",
		"identify": "imagemagick", "gs": "ghostscript", "git": "git", "make": "make", "gcc": "gcc", "cc": "gcc",
		"g++": "g++", "c++": "g++", "wkhtmltopdf": "wkhtmltopdf", "ffmpeg": "ffmpeg", "ffprobe": "ffmpeg",
		"pdftotext": "poppler-utils", "pdftoppm": "poppler-utils", "pdfinfo": "poppler-utils",
		"tesseract": "tesseract-ocr", "unzip": "unzip", "zip": "zip", "curl": "curl", "wget": "wget",
		"rsvg-convert": "librsvg2-bin", "pkg-config": "pkg-config", "cmake": "cmake", "autoconf": "autoconf",
		"libtool": "libtool", "bison": "bison", "flex": "flex", "msgfmt": "gettext", "sqlite3": "sqlite3",
		"psql": "postgresql-client", "pg_dump": "postgresql-client", "mysql": "default-mysql-client",
		"mysqldump": "default-mysql-client", "python": "python3", "python3": "python3", "xvfb-run": "xvfb"}
)

// systemPackageCandidates proposes the system packages of a header, a library or a program that the log does not find.
func systemPackageCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, _ string) []Candidate {
	type need struct{ what, pkg string }
	var needs []need
	for _, m := range missingHeader.FindAllStringSubmatch(f.Log, -1) {
		needs = append(needs, need{m[1], headerPackage(m[1])})
	}
	for _, m := range missingLinked.FindAllStringSubmatch(f.Log, -1) {
		needs = append(needs, need{"-l" + m[1], libraryPackage(m[1])})
	}
	for _, m := range missingShared.FindAllStringSubmatch(f.Log, -1) {
		if graphicsCard.MatchString(m[1]) {
			continue
		}
		needs = append(needs, need{m[1], libraryPackage(m[1])})
	}
	for _, m := range missingPkgConf.FindAllStringSubmatch(f.Log, -1) {
		needs = append(needs, need{m[1] + m[2], libraryPackage(m[1] + m[2])})
	}
	for _, re := range missingProgramAt {
		for _, m := range re.FindAllStringSubmatch(f.Log, -1) {
			name := strings.Join(m[1:], "")
			needs = append(needs, need{name, programPackage(name, c)})
		}
	}
	var out []Candidate
	for _, n := range needs {
		if n.pkg != "" {
			out = append(out, Candidate{ID: "system-package:" + n.pkg,
				Why:        "the log does not find " + n.what + "; install the system package " + n.pkg,
				Operations: []RepairOp{{Op: opAddSystemPackage, Component: c.Name, Name: n.pkg}}})
		}
	}
	return out
}

func headerPackage(header string) string {
	if pkg, ok := knownHeaders[path.Base(header)]; ok && !strings.Contains(header, "/") {
		return pkg
	}
	if folder, _, ok := strings.Cut(header, "/"); ok {
		if pkg, ok := headerFolders[folder]; ok {
			return pkg
		}
		return libraryPackage(folder)
	}
	return libraryPackage(strings.TrimSuffix(header, ".h"))
}

// libraryPackage names the development package of a library the way Debian does: libfoo-dev.
func libraryPackage(name string) string {
	name = strings.ToLower(strings.TrimPrefix(name, "lib"))
	if name == "" {
		return ""
	}
	return "lib" + name + "-dev"
}

func programPackage(name string, c recipe.Component) string {
	if pkg, ok := knownPrograms[name]; ok {
		return pkg
	}
	if c.Language == "javascript" || c.Language == "typescript" || !packageName.MatchString(name) {
		return ""
	}
	return name
}

// The constraints on the version of a language that the tools write when they refuse the one of the image.
var runtimeConstraints = map[string][]*regexp.Regexp{
	"node": {regexp.MustCompile(`The engine "node" is incompatible with this module\. Expected version "([^"]+)"`),
		regexp.MustCompile(`EBADENGINE[\s\S]{0,400}?required: \{[^}]*node: '([^']+)'`),
		regexp.MustCompile(`Node\.js version (>=?\s*v?[\d.]+) is required`),
		regexp.MustCompile(`(?i)requires? (?:a )?Node(?:\.js)? (?:version )?(>=?\s*v?\d+(?:\.\d+)*)`)},
	"python": {regexp.MustCompile(`requires a different Python: [\d.]+ not in '([^']+)'`),
		regexp.MustCompile(`does not satisfy Python ?([<>=!~^][^\s]+)`)},
	"php": {regexp.MustCompile(`requires php ([^\s]+) but your php version`),
		regexp.MustCompile(`require a PHP version "(>= [\d.]+)"`)},
	"ruby": {regexp.MustCompile(`but your Gemfile specified ([~>=<\s\d.]+[\d])`),
		regexp.MustCompile(`requires ruby version ([~>=<\s\d.,]+[\d]), which is incompatible`)},
}

// runtimeCandidates proposes the versions of the language that satisfy what the log asks for: the two that fit best.
func runtimeCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, _ string) []Candidate {
	var out []Candidate
	add := func(tool, v string) {
		out = append(out, Candidate{ID: "runtime:" + tool + "@" + v,
			Why:        "the log asks for another version of " + tool + "; build with " + tool + " " + v,
			Operations: []RepairOp{{Op: opSetRuntime, Component: c.Name, Tool: tool, Version: v}}})
	}
	for _, tool := range []string{"node", "python", "php", "ruby"} {
		if !usesTool(c, tool) {
			continue
		}
		for _, re := range runtimeConstraints[tool] {
			for _, m := range re.FindAllStringSubmatch(f.Log, -1) {
				for _, v := range versionsFor(tool, m[1]) {
					add(tool, v)
				}
			}
		}
	}
	if c.Language == "java" {
		for _, v := range javaVersions(f.Log) {
			add("java", v)
		}
	}
	return out
}

func usesTool(c recipe.Component, tool string) bool {
	if tool == "node" {
		return usesNode(c)
	}
	return c.Language == tool
}

// exactVersion is a constraint that names one patch, as a Gemfile does.
var exactVersion = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// versionsFor returns the versions of a tool that satisfy a constraint: the newest and the oldest that do, or the
// version itself when the constraint names only one.
func versionsFor(tool, constraint string) []string {
	constraint = strings.NewReplacer("~>", "~", "~=", ">=", ",", " ").Replace(strings.TrimSpace(constraint))
	if exactVersion.MatchString(constraint) {
		return []string{constraint}
	}
	var fit []version
	for _, v := range toolVersions(tool) {
		probe := v
		if tool == "node" {
			probe.minor = lastMinor
		}
		if probe.satisfies(constraint) {
			fit = append(fit, v)
		}
	}
	if len(fit) == 0 {
		return nil
	}
	newest, oldest := fit[len(fit)-1], fit[0]
	text := func(v version) string {
		if tool == "node" {
			return v.majorText()
		}
		return v.String()
	}
	if newest == oldest {
		return []string{text(newest)}
	}
	return []string{text(newest), text(oldest)}
}

// toolVersions are the versions that the build can install, the oldest first.
func toolVersions(tool string) []version {
	var out []version
	switch tool {
	case "node":
		for _, r := range nodeReleases {
			out = append(out, version{major: r.major})
		}
	case "python":
		out = slices.Clone(requiredPythons)
		slices.SortFunc(out, version.compare)
	case "php":
		out = phpVersions
	case "ruby":
		for _, r := range rubyReleases {
			out = append(out, r.version)
		}
	}
	return out
}

var (
	// newerClasses is a program compiled for a newer Java than the one that runs it; the class version minus 44 is
	// the version of Java.
	newerClasses = regexp.MustCompile(`compiled by a more recent version of the Java Runtime ` +
		`\(class file version (\d+)`)
	// javaRelease is a compiler that does not know the Java that the project asks for.
	javaRelease = regexp.MustCompile(`invalid (?:target|source) release: (?:1\.)?(\d+)|` +
		`release version (\d+) not supported`)
	// newerThanGradle is a Java newer than the Gradle of the project knows.
	newerThanGradle = regexp.MustCompile(`Unsupported class file major version (\d+)`)
)

// javaVersions returns the versions of Java that the log asks for.
func javaVersions(log string) []string {
	var out []string
	for _, m := range newerClasses.FindAllStringSubmatch(log, -1) {
		out = append(out, installableJava(number(m[1])-44))
	}
	for _, m := range javaRelease.FindAllStringSubmatch(log, -1) {
		out = append(out, installableJava(number(m[1]+m[2])))
	}
	for _, m := range newerThanGradle.FindAllStringSubmatch(log, -1) {
		for _, lts := range []int{17, 11} {
			if lts < number(m[1])-44 {
				out = append(out, strconv.Itoa(lts))
			}
		}
	}
	return out
}

// startProblem matches a component that does not know how to start, or starts a file that is not there.
var startProblem = regexp.MustCompile(`(?i)no start command|could not determine (?:how|what) to start|` +
	`Missing script: "?start|Cannot find module '/app/|can't open file '/app/|Could not find or load main class|` +
	`Unable to access jarfile|No such file or directory: '/app/`)

// startCandidates proposes the commands that the files of the project show to start it, when the log says that the
// component does not know how.
func startCandidates(_ recipe.Recipe, f *sandbox.Failure, c recipe.Component, dir string) []Candidate {
	if dir == "" || !startProblem.MatchString(f.Log) {
		return nil
	}
	var out []Candidate
	for _, s := range startCommands(c, dir) {
		if s[1] != c.BuildEnv[railpackStartCmd] {
			out = append(out, Candidate{ID: "start:" + s[0], Why: "start the component with " + s[1],
				Operations: []RepairOp{{Op: opSetStartCommand, Component: c.Name, Command: s[1]}}})
		}
	}
	return out
}

// startCommands returns a label and a command for each way to start that the files at dir show.
func startCommands(c recipe.Component, dir string) [][2]string {
	has := func(name string) bool { return fileExists(filepath.Join(dir, filepath.FromSlash(name))) }
	switch c.Language {
	case "javascript", "typescript":
		return nodeStarts(dir, has)
	case "python":
		return pythonStarts(dir, has)
	}
	return otherStarts(c, has)
}

func nodeStarts(dir string, has func(string) bool) [][2]string {
	var out [][2]string
	pkg, _ := readPackage(dir)
	for _, s := range []string{"start", "serve", "start:prod", "prod", "production", "server"} {
		if pkg.Scripts[s] != "" {
			out = append(out, [2]string{"npm-run-" + s, "npm run " + s})
		}
	}
	for _, file := range append([]string{pkg.Main}, mainFiles...) {
		if file != "" && has(file) {
			out = append(out, [2]string{"node-" + file, "node " + file})
		}
	}
	return out
}

func pythonStarts(dir string, has func(string) bool) [][2]string {
	var out [][2]string
	if web := procfileWeb(dir); web != "" {
		out = append(out, [2]string{"procfile", web})
	}
	if has("manage.py") {
		out = append(out, [2]string{"manage.py", "python manage.py runserver 0.0.0.0:$PORT --noreload"})
	}
	for _, file := range railpackMain {
		if has(file) {
			out = append(out, [2]string{"python-" + file, "python " + file})
		}
	}
	return out
}

func otherStarts(c recipe.Component, has func(string) bool) [][2]string {
	var out [][2]string
	switch c.Language {
	case "php":
		if has("artisan") {
			out = append(out, [2]string{"artisan", "php artisan serve --host=0.0.0.0 --port=$PORT"})
		}
		if has("public/index.php") {
			out = append(out, [2]string{"php-public", "php -S 0.0.0.0:$PORT -t public"})
		}
		if has("index.php") {
			out = append(out, [2]string{"php-root", "php -S 0.0.0.0:$PORT"})
		}
	case "ruby":
		if has("bin/rails") {
			out = append(out, [2]string{"rails", "bundle exec rails server -b 0.0.0.0 -p $PORT"})
		}
		if has("config.ru") {
			out = append(out, [2]string{"rackup", "bundle exec rackup -o 0.0.0.0 -p $PORT"})
		}
	case "java":
		if has("pom.xml") {
			out = append(out, [2]string{"jar-maven", "java $JAVA_OPTS -Dserver.port=$PORT -jar target/*.jar"})
		}
		if has("build.gradle") || has("build.gradle.kts") {
			out = append(out, [2]string{"jar-gradle", "java $JAVA_OPTS -Dserver.port=$PORT -jar build/libs/*.jar"})
		}
	}
	return out
}
