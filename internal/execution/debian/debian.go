package debian

import (
	"bufio"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/camtordev/bunji/internal/execution/sandbox"
)

// indexURL is where Debian publishes its index: its release and the architecture go in it.
const indexURL = "https://deb.debian.org"

// indexTimeout is for the whole index, of some twelve megabytes.
const indexTimeout = 3 * time.Minute

// buildRelease is the Debian of the images with which Railpack builds.
const buildRelease = "trixie"

// maxIndexLine is more than the longest line of the index.
const maxIndexLine = 1 << 20

// Finder finds the packages of the libraries that an image lacks.
type Finder struct {
	commander sandbox.Commander
	client    *http.Client
	base      string
}

// New returns a Finder that runs docker with commander. base is the address of the mirror; empty means the one of
// Debian.
func New(commander sandbox.Commander, base string) *Finder {
	if base == "" {
		base = indexURL
	}
	return &Finder{commander: commander, client: &http.Client{Timeout: indexTimeout}, base: base}
}

// look prints the system of the image and, for each file that needs the library $1 and does not find it, everything
// that this file does not find: a program names only the first one.
const look = `. /etc/os-release; echo "system $ID $VERSION_CODENAME $(dpkg --print-architecture)"
find / -xdev \( -path /proc -o -path /sys \) -prune -o -type f \( -name '*.so' -o -name '*.so.*' -o -name '*.node' \) \
-print 2>/dev/null | while read -r f; do
o=$(ldd "$f" 2>/dev/null) || continue
case "$o" in *"$1 => not found"*) echo "$o" | grep 'not found';; esac
done`

var (
	systemLine = regexp.MustCompile(`(?m)^system debian ([a-z]+) ([a-z0-9]+)\s*$`)
	lostLine   = regexp.MustCompile(`(?m)^\s*(\S+\.so[\w.]*) => not found`)
)

// Packages returns the packages with library and with what else is missing in image for the files that need it,
// sorted. It is empty when the image is not of Debian or when no package has them.
func (f *Finder) Packages(ctx context.Context, image, library string) ([]string, error) {
	out, err := f.commander.Run(ctx, sandbox.Cmd{Name: "docker", Args: []string{"run", "--rm", "--network", "none",
		"--entrypoint", "sh", image, "-c", look, "sh", library}})
	if err != nil {
		// The image was not built: the build itself needs the library, in the Debian of Railpack.
		out = "system debian " + buildRelease + " " + runtime.GOARCH + "\n"
	}
	system := systemLine.FindStringSubmatch(out)
	if system == nil {
		return nil, nil
	}
	wanted := map[string]string{library: ""}
	for _, m := range lostLine.FindAllStringSubmatch(out, -1) {
		wanted[m[1]] = ""
	}
	if err := f.search(ctx, system[1], system[2], wanted); err != nil {
		return nil, err
	}
	var packages []string
	for _, name := range wanted {
		if name != "" && !slices.Contains(packages, name) {
			packages = append(packages, name)
		}
	}
	slices.Sort(packages)
	return packages, nil
}

// search reads the index of a release and gives to each file of wanted its package.
func (f *Finder) search(ctx context.Context, release, arch string, wanted map[string]string) error {
	address := fmt.Sprintf("%s/debian/dists/%s/main/Contents-%s.gz", f.base, release, arch)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return fmt.Errorf("debian: index: %w", err)
	}
	resp, err := f.client.Do(req)
	if err != nil {
		return fmt.Errorf("debian: index: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("debian: index: %s", resp.Status)
	}
	text, err := gzip.NewReader(resp.Body)
	if err != nil {
		return fmt.Errorf("debian: index: %w", err)
	}
	return read(text, wanted)
}

// read gives to each file of wanted the package that has it in one of the folders where the linker looks. Of several
// packages, the one with the shortest name is the plain library.
func read(index io.Reader, wanted map[string]string) error {
	lines := bufio.NewScanner(index)
	lines.Buffer(nil, maxIndexLine)
	for lines.Scan() {
		file, packages, ok := cut(lines.Text())
		if !ok {
			continue
		}
		folder, name, ok := cutLast(file)
		best, asked := wanted[name]
		if !ok || !asked || !linkerFolder.MatchString(folder) {
			continue
		}
		for p := range strings.SplitSeq(packages, ",") {
			_, p, _ = cutLast("/" + p)
			if best == "" || len(p) < len(best) {
				best = p
			}
		}
		wanted[name] = best
	}
	if err := lines.Err(); err != nil {
		return fmt.Errorf("debian: read the index: %w", err)
	}
	return nil
}

// linkerFolder matches the folders of the libraries, without the ones of other architectures and of single programs.
var linkerFolder = regexp.MustCompile(`^(?:usr/)?lib(?:/[a-z0-9_]+-linux-gnu(?:eabihf)?)?$`)

// cut splits a line of the index: the file, spaces and its packages.
func cut(line string) (file, packages string, ok bool) {
	i := strings.LastIndexAny(line, " \t")
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), line[i+1:], true
}

// cutLast splits a path at its last slash.
func cutLast(p string) (folder, name string, ok bool) {
	i := strings.LastIndexByte(p, '/')
	if i < 0 {
		return "", p, false
	}
	return p[:i], p[i+1:], true
}
