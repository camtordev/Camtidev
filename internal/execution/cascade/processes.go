package cascade

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Undeclared is a background process the detection suspects but cannot determine; the dev declares it in the
// recipe (CA-EJE-07.3).
type Undeclared struct {
	// Type is always undeclared_process.
	Type string `json:"type"`
	// Component is the component the hint comes from.
	Component string `json:"component"`
	// Hint says what was found and how to declare it.
	Hint string `json:"hint"`
}

// Background is what the detection found about background work, by component path.
type Background struct {
	Processes  []DetectedProcess
	Scheduler  *DetectedScheduler
	Undeclared []Undeclared
}

// DetectedProcess is a process found in a component directory.
type DetectedProcess struct {
	Path, Name, Command, Source string
}

// DetectedScheduler is the scheduler command of a component directory.
type DetectedScheduler struct{ Path, Command string }

const (
	laravelQueue     = "php artisan queue:work"
	laravelScheduler = "php artisan schedule:run"
)

var (
	queueVar      = regexp.MustCompile(`(?m)^QUEUE_CONNECTION\s*=\s*['"]?([A-Za-z0-9_-]*)`)
	workerScript  = regexp.MustCompile(`(?i)(worker|queue|consumer|cron|scheduler|jobs?)`)
	procfileLine  = regexp.MustCompile(`^([A-Za-z0-9_-]+)\s*:\s*(\S.*)$`)
	scheduleFiles = []string{"routes/console.php", "app/Console/Kernel.php"}
	scheduleCalls = regexp.MustCompile(`Schedule::|->schedule\(|\$schedule->`)
)

// detectBackground looks for the Procfile, the commands the framework needs and the scripts that look like workers,
// in the order of the spec: Procfile, then the adapter (HU-EJE-07).
func detectBackground(root string, comps []Component) Background {
	var bg Background
	for _, c := range comps {
		if isFrontend(c) || c.Language == "static" {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(c.Path))
		procs := procfile(dir)
		for _, p := range procs {
			bg.Processes = append(bg.Processes, DetectedProcess{Path: c.Path, Name: p[0], Command: p[1],
				Source: recipe.SourceProcfile})
		}
		if c.Framework == "laravel" {
			bg.laravel(c.Path, dir, procs)
		}
		bg.Undeclared = append(bg.Undeclared, scripts(c.Path, dir, procs)...)
	}
	return bg
}

// laravel adds the queue worker when the queue is not synchronous, and the scheduler when the project schedules tasks.
func (bg *Background) laravel(path, dir string, procs [][2]string) {
	data, _ := os.ReadFile(filepath.Join(dir, ".env.example"))
	if m := queueVar.FindSubmatch(data); m != nil && string(m[1]) != "" && string(m[1]) != "sync" &&
		!slices.ContainsFunc(procs, func(p [2]string) bool { return strings.Contains(p[1], "queue:work") }) {
		bg.Processes = append(bg.Processes, DetectedProcess{Path: path, Name: "queue", Command: laravelQueue,
			Source: recipe.SourceAdapter})
	}
	for _, f := range scheduleFiles {
		if src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f))); err == nil && scheduleCalls.Match(src) {
			bg.Scheduler = &DetectedScheduler{Path: path, Command: laravelScheduler}
			return
		}
	}
}

// procfile returns the name and command of every process of the Procfile except the web one and the release step.
func procfile(dir string) [][2]string {
	f, err := os.Open(filepath.Join(dir, "Procfile"))
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out [][2]string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := procfileLine.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil || m[1] == "web" || m[1] == "release" {
			continue
		}
		out = append(out, [2]string{strings.ToLower(m[1]), m[2]})
	}
	return out
}

// scripts reports the package.json scripts that look like workers and are not already a process: the project
// may need them, but the detection cannot tell how they are meant to run.
func scripts(path, dir string, procs [][2]string) []Undeclared {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return nil
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return nil
	}
	var out []Undeclared
	for _, name := range sortedKeys(pkg.Scripts) {
		cmd := pkg.Scripts[name]
		isProcess := slices.ContainsFunc(procs, func(p [2]string) bool { return p[1] == cmd })
		if !workerScript.MatchString(name) || isProcess {
			continue
		}
		out = append(out, Undeclared{Type: "undeclared_process", Component: componentName(path),
			Hint: "package.json script \"" + name + "\" (" + cmd + ") looks like a background process; declare it " +
				"under processes: in .bunji/recipe.yml"})
	}
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// apply puts the detected processes and scheduler into a fresh recipe.
func (bg Background) apply(rc *recipe.Recipe) {
	for _, p := range bg.Processes {
		rc.Processes = append(rc.Processes, recipe.Process{Name: processName(rc.Processes, p.Name),
			Component: componentName(p.Path), Command: p.Command, Source: p.Source})
	}
	if bg.Scheduler != nil {
		rc.Scheduler = &recipe.Scheduler{Component: componentName(bg.Scheduler.Path), Command: bg.Scheduler.Command}
	}
}

// processName makes the name of a process unique among the ones already added.
func processName(have []recipe.Process, name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(have, func(p recipe.Process) bool { return p.Name == n })
	}
	if name = "proc-" + name; !taken(name) {
		return name
	}
	for i := 2; ; i++ {
		if n := name + "-" + strconv.Itoa(i); !taken(n) {
			return n
		}
	}
}
