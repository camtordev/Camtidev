package cascade

import (
	"slices"
	"strings"
)

// firstCompiled are the first versions with compiled files for the oldest Python of the build, of the packages that
// take very long to compile or cannot be compiled any more. All of them came out before oldestLimit. Taken from PyPI.
var firstCompiled = map[string][3]int{
	"numpy": {1, 19, 3}, "pandas": {1, 1, 3}, "scipy": {1, 5, 4}, "scikit-learn": {0, 24, 0}, "matplotlib": {3, 3, 3},
	"h5py": {3, 0, 0}, "shapely": {1, 7, 1}, "scikit-image": {0, 18, 0}, "statsmodels": {0, 12, 1}, "torch": {1, 7, 1},
	"grpcio": {1, 33, 1},
}

// overridesFile is of the build, never of the project.
const overridesFile = "/tmp/bunji-overrides.txt"

// overrides returns the commands that prepare the installer to change the version of a package that cannot be built any
// more by the next one that can: with any Python, the ones with the same interface; with the oldest one, because the
// one of the project is not available, also the ones that only had compiled files for that (pandas 1.0 in tech-blog).
func overrides(packages string, oldest bool) string {
	var pins []string
	if oldPsycopg.MatchString(packages) {
		pins = append(pins, "psycopg2==2.8.6", "psycopg2-binary==2.8.6")
	}
	if oldest {
		pins = append(pins, uncompiled(packages)...)
	}
	if len(pins) == 0 {
		return ""
	}
	var out strings.Builder
	redirect := " > "
	for _, p := range pins {
		out.WriteString(" && echo " + p + redirect + overridesFile)
		redirect = " >> "
	}
	return out.String() + " && export UV_OVERRIDE=" + overridesFile
}

// uncompiled returns the first compiled version of each package that is fixed to an older one.
func uncompiled(packages string) []string {
	var out []string
	for _, m := range exactPin.FindAllStringSubmatch(packages, -1) {
		first, ok := firstCompiled[m[1]]
		if asked := [3]int{number(m[2]), number(m[3]), number(m[4])}; !ok || slices.Compare(asked[:], first[:]) >= 0 {
			continue
		}
		pin := m[1] + "==" + version{first[0], first[1]}.String() + "." + version{major: first[2]}.majorText()
		if !slices.Contains(out, pin) {
			out = append(out, pin)
		}
	}
	return out
}
