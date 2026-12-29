package cascade

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// library is a system library and the packages that need it, by a pattern on their manifests in lower case.
type library struct {
	needed *regexp.Regexp
	apt    []string
}

// pango are the libraries that draw the PDF files of WeasyPrint; its versions before 53 use the ones of cairo.
var pango = []string{"libpango-1.0-0", "libpangoft2-1.0-0", "libpangocairo-1.0-0", "libharfbuzz-subset0", "libcairo2",
	"libgdk-pixbuf-2.0-0", "shared-mime-info"}

// pythonLibraries are the libraries of the packages of Python that do not bring their own.
var pythonLibraries = []library{
	{pythonPackage("weasyprint|django-weasyprint|flask-weasyprint"), pango},
	{pythonPackage("cairocffi|cairosvg"), []string{"libcairo2"}},
	{pythonPackage("pycairo|xhtml2pdf|rlpycairo"), []string{"libcairo2-dev", "pkg-config"}},
	{pythonPackage("gdal|django-leaflet|django-geojson"), []string{"gdal-bin", "libgdal-dev", "libgeos-dev",
		"libproj-dev"}},
	{pythonPackage("python-magic"), []string{"libmagic1"}},
	{pythonPackage("python-ldap|django-auth-ldap"), []string{"libldap2-dev", "libsasl2-dev"}},
	{pythonPackage("xmlsec|python3-saml"), []string{"libxml2-dev", "libxmlsec1-dev", "libxmlsec1-openssl",
		"pkg-config"}},
	{pythonPackage("opencv-python|opencv-contrib-python"), []string{"libgl1", "libglib2.0-0"}},
	{pythonPackage("pyzbar"), []string{"libzbar0"}},
	{pythonPackage("pytesseract"), []string{"tesseract-ocr"}},
	{pythonPackage("pygraphviz"), []string{"graphviz", "libgraphviz-dev"}},
	{pythonPackage("graphviz"), []string{"graphviz"}},
	{pythonPackage("pyodbc|django-mssql-backend|mssql-django"), []string{"unixodbc-dev"}},
	{pythonPackage("soundfile|librosa"), []string{"libsndfile1"}},
	{pythonPackage("pycurl"), []string{"libcurl4-openssl-dev", "libssl-dev"}},
	{pythonPackage("pylibmc"), []string{"libmemcached-dev"}},
}

// pythonPackage returns the pattern of some packages in a requirements file, a pyproject.toml or a list of names.
func pythonPackage(names string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)(?:^|[\s"'])(?:` + names + `)(?:\[[^\]]*\])?\s*(?:$|[\s"',;=<>~!@])`)
}

// gemLibraries are the libraries of the gems that do not bring their own; Railpack knows the ones of PostgreSQL, MySQL,
// ImageMagick and libvips.
var gemLibraries = []library{
	{gem("ffi"), []string{"libffi-dev"}},
	{gem("sqlite3"), []string{"libsqlite3-dev"}},
	{gem("mimemagic"), []string{"shared-mime-info"}},
	{gem("idn-ruby"), []string{"libidn-dev"}},
	{gem("curb"), []string{"libcurl4-openssl-dev"}},
	{gem("ruby-filemagic"), []string{"libmagic-dev"}},
	{gem("charlock_holmes"), []string{"libicu-dev"}},
	{gem("dalli-elasticache|memcached"), []string{"libsasl2-dev", "libmemcached-dev"}},
}

// gem returns the pattern of some gems in a Gemfile or its lock file.
func gem(names string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*(?:gem\s+['"])?(?:` + names + `)(?:['"]|\s\()`)
}

// addPythonLibraries adds the system libraries of the packages of a Python component.
func addPythonLibraries(c *recipe.Component, packages string) {
	addNeeded(c, pythonLibraries, packages)
}

// addGemLibraries adds the system libraries of the gems of a Ruby component.
func addGemLibraries(c *recipe.Component, gems string) { addNeeded(c, gemLibraries, gems) }

func addNeeded(c *recipe.Component, libraries []library, packages string) {
	for _, l := range libraries {
		if l.needed.MatchString(packages) {
			installSystem(c, l.apt...)
		}
	}
}

// railpackOwn in a list of system packages stands for the ones that Railpack finds by itself, which it otherwise leaves
// out of the image.
const railpackOwn = "..."

// installSystem adds system packages to the build and to the image of c, and reports whether some was not there.
func installSystem(c *recipe.Component, names ...string) bool {
	added := false
	for _, v := range aptVars {
		have := strings.Fields(c.BuildEnv[v])
		if !slices.Contains(have, railpackOwn) {
			have = append([]string{railpackOwn}, have...)
		}
		for _, name := range names {
			if !slices.Contains(have, name) {
				have, added = append(have, name), true
			}
		}
		setVar(&c.BuildEnv, v, strings.Join(have, " "))
	}
	return added
}

// sharedLibraries are the system packages of the libraries that a program names when it does not find them.
var sharedLibraries = []library{
	{regexp.MustCompile(`cannot load library '?(?:lib)?(?:pango|gobject|harfbuzz|fontconfig)`), pango},
	{regexp.MustCompile(`no library called "(?:lib)?cairo|libcairo\.so`), []string{"libcairo2"}},
	{regexp.MustCompile(`Could not find the GDAL library|libgdal\.so`), []string{"gdal-bin", "libgdal-dev"}},
	{regexp.MustCompile(`failed to find libmagic|libmagic\.so`), []string{"libmagic1"}},
	{regexp.MustCompile(`libGL\.so`), []string{"libgl1"}},
	{regexp.MustCompile(`libgthread-2\.0\.so|libglib-2\.0\.so`), []string{"libglib2.0-0"}},
	{regexp.MustCompile(`libpq\.so`), []string{"libpq5"}},
	{regexp.MustCompile(`libmariadb\.so|libmysqlclient\.so`), []string{"default-libmysqlclient-dev"}},
	{regexp.MustCompile(`libxslt\.so|libexslt\.so|libxml2\.so|libxml/xmlversion\.h`),
		[]string{"libxml2-dev", "libxslt1-dev"}},
	{regexp.MustCompile(`libsqlite3\.so|sqlite3\.h`), []string{"libsqlite3-dev"}},
	{regexp.MustCompile(`libodbc\.so|sql\.h: No such file`), []string{"unixodbc-dev"}},
	{regexp.MustCompile(`libzbar\.so|Unable to find zbar`), []string{"libzbar0"}},
	{regexp.MustCompile(`libffi\.so`), []string{"libffi-dev"}},
	{regexp.MustCompile(`libjpeg\.so`), []string{"libjpeg-dev"}},
	{regexp.MustCompile(`libicu\w+\.so|unicode/\w+\.h: No such file`), []string{"libicu-dev"}},
	{regexp.MustCompile(`OSError: protocol not found`), []string{"netbase"}},
	{regexp.MustCompile(`Could not find MIME type database`), []string{"shared-mime-info"}},
}

// addMissingLibrary installs the system libraries that the failure of a component names, each one once.
func (c Cascade) addMissingLibrary(ctx context.Context, rc *recipe.Recipe, f *sandbox.Failure) bool {
	i := slices.IndexFunc(rc.Components, func(x recipe.Component) bool { return x.Name == f.Component })
	if i < 0 || rc.Components[i].Language == "php" {
		return false // the images of PHP have their own way
	}
	x := &rc.Components[i]
	if c.installLost(ctx, x, f.Log) {
		return true
	}
	for _, l := range sharedLibraries {
		if l.needed.MatchString(f.Log) && installSystem(x, l.apt...) {
			c.logger().InfoContext(ctx, "installing a system library", "component", x.Name, "packages", l.apt)
			return true
		}
	}
	return false
}

// lostLibrary matches how the linker says that a library is not there.
var lostLibrary = regexp.MustCompile(`(lib[\w.+-]+\.so[\w.]*): cannot open shared object file`)

// installLost installs the packages of the library that the linker did not find, with the other ones that its program
// lacks too. The table of sharedLibraries stays for the programs that say it with their own words.
func (c Cascade) installLost(ctx context.Context, x *recipe.Component, log string) bool {
	m := lostLibrary.FindStringSubmatch(log)
	if m == nil || c.Libraries == nil || x.Image == "" {
		return false
	}
	packages, err := c.Libraries.Packages(ctx, x.Image, m[1])
	if err != nil {
		c.logger().WarnContext(ctx, "the packages of a library could not be found", "library", m[1], "error", err)
		return false
	}
	if len(packages) == 0 || !installSystem(x, packages...) {
		return false
	}
	c.logger().InfoContext(ctx, "installing system libraries", "component", x.Name, "library", m[1],
		"packages", packages)
	return true
}
