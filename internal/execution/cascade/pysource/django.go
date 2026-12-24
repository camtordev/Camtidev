package pysource

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// djangoHeader matches the line that "startproject" writes at the start of the settings.
var djangoHeader = regexp.MustCompile(`using Django (\d+\.\d+)`)

// djangoReleases are the months when the series of Django came out. The later ones have the format of the packages of
// today.
var djangoReleases = map[string]string{
	"1.8": "2015-04", "1.9": "2015-12", "1.10": "2016-08", "1.11": "2017-04", "2.0": "2017-12", "2.1": "2018-08",
	"2.2": "2019-04", "3.0": "2019-12", "3.1": "2020-08", "3.2": "2021-04", "4.0": "2021-12", "4.1": "2022-08",
	"4.2": "2023-04", "5.0": "2023-12", "5.1": "2024-08", "5.2": "2025-04",
}

// seriesLife is how long after its release the projects that a series of Django created are still written.
const seriesLife = 18

// ManageDir returns the folder of the manage.py of Django nearest to the root, "." for the root itself, or "".
func (s *Source) ManageDir() string {
	for _, f := range s.files {
		if path.Base(f.path) == "manage.py" && importsDjango.MatchString(f.code) {
			return path.Dir(f.path)
		}
	}
	return ""
}

var (
	importsDjango = regexp.MustCompile(`(?m)^\s*(?:from|import)\s+django\b`)
	staticFiles   = regexp.MustCompile(`['"]django\.contrib\.staticfiles['"]`)
)

// wsgiSetting matches the application that the settings of Django give to a web server.
var wsgiSetting = regexp.MustCompile(`(?m)^\s*WSGI_APPLICATION\s*=\s*['"]([\w.]+)\.(\w+)['"]`)

// WSGIApplication returns the application of a Django project as gunicorn names it, "shop.wsgi:application", or "".
func (s *Source) WSGIApplication() string {
	for _, f := range s.files {
		if m := wsgiSetting.FindStringSubmatch(f.code); m != nil {
			return m[1] + ":" + m[2]
		}
	}
	return ""
}

// ServesStatic reports whether the development server of Django can serve the static files of the project.
func (s *Source) ServesStatic() bool { return s.mentions(staticFiles) }

// ListsStatic reports whether the pages need the list of static files that collectstatic makes: without it, the
// storages that put a hash in their names, as the ones of WhiteNoise, make every page an error.
func (s *Source) ListsStatic() bool { return s.mentions(staticList) }

// staticList matches the storages with a list.
var staticList = regexp.MustCompile(`ManifestStaticFilesStorage|ManifestFilesMixin`)

// DjangoSeries returns the series of Django that created the project, as "2.1", and the date until which its packages
// were written, zero for a series that is not known. Both are empty when the settings do not say it.
func (s *Source) DjangoSeries() (series string, until time.Time) {
	for _, f := range s.files {
		m := djangoHeader.FindStringSubmatch(f.header)
		if m == nil {
			continue
		}
		if released, err := time.Parse("2006-01", djangoReleases[m[1]]); err == nil {
			until = released.AddDate(0, seriesLife, 0)
		}
		return m[1], until
	}
	return "", time.Time{}
}

// quotedText matches a text of the settings that may be a folder.
var quotedText = regexp.MustCompile(`['"]([\w-]+)['"]`)

// AskedFolders returns the names of the settings that are the one of a folder except for its case, by folder. The
// computers of many authors do not tell "Templates" from "templates", and Linux does.
func (s *Source) AskedFolders(folders []string) map[string]string {
	out := map[string]string{}
	for _, f := range s.files {
		if !strings.Contains(f.path, "settings") {
			continue
		}
		for _, m := range quotedText.FindAllStringSubmatch(f.code, -1) {
			for _, folder := range folders {
				if folder != m[1] && strings.EqualFold(folder, m[1]) && !slices.Contains(folders, m[1]) {
					out[folder] = m[1]
				}
			}
		}
	}
	return out
}
