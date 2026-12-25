package cascade

import (
	"cmp"
	"encoding/base64"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// A list of packages written from the machine of the author ("pip freeze" in Windows) has some that exist for no other
// system, and one of them stops the installation of all the others (mini-digi). The code can only use them there, so
// they are left out here.

// foreignPackages are the packages of PyPI with files for Windows or macOS only, and the ones that need them.
const foreignPackages = `pywin32|pypiwin32|pywin32-ctypes|pywinpty|win32-setctime|windows-curses|winshell|wmi|` +
	`winrt[\w.-]*|pyreadline|win10toast|win32security|pycaw|appnope|py2app|macholib|pyobjc[\w.-]*`

// foreignLine matches one of them in a requirements file, unless its line already says for which system it is.
var foreignLine = regexp.MustCompile(`(?mi)^[ \t]*(?:` + foreignPackages + `)[ \t]*(?:[=<>~!][^;\n]*)?(?:#[^\n]*)?\r?$`)

const (
	linuxRequirements = "/tmp/bunji-requirements.txt"
	plainInstall      = newVenv + " && " + venvBin + "/pip install -r " + requirementsFile
)

// withoutForeign installs the components of Python without the packages of other systems, whatever way of installing
// them the recipe has.
func withoutForeign(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		dir := filepath.Join(src, filepath.FromSlash(c.Path))
		if c.Language != "python" || pythonManifest(dir) != requirementsFile {
			continue
		}
		list := readFile(dir, requirementsFile)
		command := cmp.Or(c.BuildEnv[railpackInstallCmd], plainInstall)
		if !foreignLine.MatchString(list) || requirementsInclude.MatchString(list) ||
			!strings.Contains(command, "-r "+requirementsFile) {
			continue
		}
		filter := `grep -viE '^[[:space:]]*(` + strings.NewReplacer(`\w`, `[:alnum:]_`).Replace(foreignPackages) +
			`)[[:space:]]*([=<>~!#]|$)' ` + requirementsFile + " > " + linuxRequirements
		command = strings.ReplaceAll(command, "-r "+requirementsFile, "-r "+linuxRequirements)
		setInstall(c, unquoted(filter)+" && "+command)
	}
}

// unquoted writes a command of a shell without any character that has a meaning for one: Railpack loses the quotes of
// the commands of the build.
func unquoted(command string) string {
	return "echo " + base64.StdEncoding.EncodeToString([]byte(command)) + " | base64 -d | sh"
}
