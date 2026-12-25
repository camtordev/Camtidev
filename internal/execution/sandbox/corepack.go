package sandbox

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// newestCorepack is how a plan of Railpack installs the program that gets the package manager that the project fixes
// in its package.json. Its last version stops with a Node of the year before (mood_opus, with Node 20).
const newestCorepack = "corepack@latest"

// miseNode matches the version of Node in the tools that the plan installs, as the text of a JSON string has it.
var miseNode = regexp.MustCompile(`\\n\s*node = \\"(\d+)\.(\d+)\.(\d+)\\"`)

// corepacks are the versions of Corepack with the first Node that each one takes, from its own package.json, the newest
// first.
var corepacks = []struct {
	node    [3]int
	version string
}{
	{[3]int{26, 0, 0}, "latest"},
	{[3]int{25, 0, 0}, "0.33"},
	{[3]int{24, 15, 0}, "latest"},
	{[3]int{24, 0, 0}, "0.34"},
	{[3]int{23, 0, 0}, "0.33"},
	{[3]int{22, 22, 2}, "latest"},
	{[3]int{22, 11, 0}, "0.34"},
	{[3]int{21, 0, 0}, "0.30"},
	{[3]int{20, 10, 0}, "0.34"},
	{[3]int{18, 17, 1}, "0.24"},
	{[3]int{16, 20, 0}, "0.20"},
}

// oldestCorepack is for the versions of Node before all of those.
const oldestCorepack = "0.17"

// corepackFor returns the version of Corepack that works with a version of Node.
func corepackFor(node [3]int) string {
	for _, c := range corepacks {
		if slices.Compare(node[:], c.node[:]) >= 0 {
			return c.version
		}
	}
	return oldestCorepack
}

// adaptCorepack makes a plan install the Corepack that works with its own Node.
func adaptCorepack(plan string) error {
	data, err := os.ReadFile(plan)
	if errors.Is(err, fs.ErrNotExist) {
		return nil // the build says it better
	}
	if err != nil {
		return fmt.Errorf("sandbox: read the build plan: %w", err)
	}
	m := miseNode.FindSubmatch(data)
	if m == nil || !strings.Contains(string(data), newestCorepack) {
		return nil
	}
	var node [3]int
	for i := range node {
		node[i], _ = strconv.Atoi(string(m[i+1])) // the expression only takes digits
	}
	text := strings.ReplaceAll(string(data), newestCorepack, "corepack@"+corepackFor(node))
	if err := os.WriteFile(plan, []byte(text), 0o600); err != nil {
		return fmt.Errorf("sandbox: write the build plan: %w", err)
	}
	return nil
}
