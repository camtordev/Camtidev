package cascade

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// pinReleases are the months of the first release of some series, by package, for the packages that web applications
// fix most often. The date of the last commit says until when a project was touched; its versions say when it was made.
var pinReleases = map[string]map[string]string{
	"flask": {"0.10": "2013-06", "0.11": "2016-05", "0.12": "2016-12", "1.0": "2018-04", "1.1": "2019-07",
		"2.0": "2021-05", "2.1": "2022-03", "2.2": "2022-08", "2.3": "2023-04", "3.0": "2023-09", "3.1": "2024-11"},
	"django": {"1.8": "2015-04", "1.9": "2015-12", "1.10": "2016-08", "1.11": "2017-04", "2.0": "2017-12",
		"2.1": "2018-08", "2.2": "2019-04", "3.0": "2019-12", "3.1": "2020-08", "3.2": "2021-04", "4.0": "2021-12",
		"4.1": "2022-08", "4.2": "2023-04", "5.0": "2023-12", "5.1": "2024-08", "5.2": "2025-04", "6.0": "2025-12"},
	"werkzeug": {"0.12": "2017-03", "0.14": "2017-12", "0.15": "2019-03", "0.16": "2019-09", "1.0": "2020-02",
		"2.0": "2021-05", "2.1": "2022-03", "2.2": "2022-07", "2.3": "2023-04", "3.0": "2023-09", "3.1": "2024-11"},
	"sqlalchemy": {"1.0": "2015-04", "1.1": "2016-10", "1.2": "2017-12", "1.3": "2019-03", "1.4": "2021-03",
		"2.0": "2023-01"},
	"numpy": {"1.18": "2019-12", "1.19": "2020-06", "1.20": "2021-01", "1.21": "2021-06", "1.22": "2021-12",
		"1.23": "2022-06", "1.24": "2022-12", "1.25": "2023-06", "1.26": "2023-09", "2.0": "2024-06", "2.1": "2024-08",
		"2.2": "2024-12", "2.3": "2025-06"},
}

var (
	pinLine = regexp.MustCompile(`(?m)^\s*([a-z0-9._-]+)(?:\[[^\]\n]*\])?\s*==\s*(\d+)\.(\d+)`)
	// oldPsycopg matches the versions of psycopg2 that do not compile with the PostgreSQL of the image.
	oldPsycopg = regexp.MustCompile(`(?m)^\s*psycopg2(?:-binary)?\s*==\s*2\.[0-7]\b`)
)

// timeOf returns when a project was made: some months after the newest of its fixed versions, if that is before its
// last commit. The packages are the text of its manifest, in lower case.
func timeOf(packages string, commit time.Time) time.Time {
	var newest time.Time
	for _, m := range pinLine.FindAllStringSubmatch(packages, -1) {
		if released := releaseOf(m[1], m[2], m[3]); released.After(newest) {
			newest = released
		}
	}
	if newest.IsZero() {
		return commit
	}
	if made := newest.AddDate(0, 6, 0); made.Before(commit) {
		return made
	}
	return commit
}

// releaseOf returns the month of a version, zero when it is not known. The version of the packages of certificates and
// time zones is their date.
func releaseOf(name, major, minor string) time.Time {
	month := pinReleases[name][major+"."+minor]
	if name == "certifi" || name == "pytz" || name == "tzdata" {
		if n, err := strconv.Atoi(minor); err == nil && n < 10 {
			minor = "0" + strconv.Itoa(n)
		}
		month = major + "-" + minor
	}
	released, err := time.Parse("2006-01", month)
	if err != nil {
		return time.Time{}
	}
	return released
}

// overrides returns the commands that prepare the installer to change the version of a package that cannot be built any
// more by the next one with the same interface. The file is of the build, never of the project.
func overrides(packages string) string {
	if !oldPsycopg.MatchString(packages) {
		return ""
	}
	return strings.Join([]string{" && echo psycopg2==2.8.6 > /tmp/bunji-overrides.txt",
		"echo psycopg2-binary==2.8.6 >> /tmp/bunji-overrides.txt",
		"export UV_OVERRIDE=/tmp/bunji-overrides.txt"}, " && ")
}
