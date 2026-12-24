package pack

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ExecDocker is the Docker of the packager and the deployer: the docker CLI.
type ExecDocker struct {
	// Binary is the docker executable; empty is "docker".
	Binary string
}

// run executes docker and returns its standard output; the error carries the end of its standard error.
func (x ExecDocker) run(ctx context.Context, env []string, args ...string) ([]byte, error) {
	bin := x.Binary
	if bin == "" {
		bin = "docker"
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.Bytes(), fmt.Errorf("docker %s: %w: %s", args[0], err, lastLines(stderr.String(), 5))
	}
	return stdout.Bytes(), nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// ImageID returns the ID of a local image.
func (x ExecDocker) ImageID(ctx context.Context, ref string) (string, error) {
	out, err := x.run(ctx, nil, "image", "inspect", "--format", "{{.Id}}", ref)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// Save writes the images to a tar file.
func (x ExecDocker) Save(ctx context.Context, path string, refs []string) error {
	_, err := x.run(ctx, nil, append([]string{"save", "-o", path}, refs...)...)
	return err
}

// Load loads the images of a tar file.
func (x ExecDocker) Load(ctx context.Context, path string) error {
	_, err := x.run(ctx, nil, "load", "-q", "-i", path)
	return err
}

// dumpScripts are the commands that print the database, as SQL or as an archive of mongodump, with the variables of
// the official images; the password goes through MYSQL_PWD, never on the command line.
var dumpScripts = map[string]string{
	"postgres": `pg_dump -U "${POSTGRES_USER:-postgres}" --no-owner --no-privileges ` +
		`"${POSTGRES_DB:-${POSTGRES_USER:-postgres}}"`,
	"mysql": `d=$(command -v mysqldump || command -v mariadb-dump); ` +
		`MYSQL_PWD="${MYSQL_ROOT_PASSWORD:-$MARIADB_ROOT_PASSWORD}" "$d" -uroot --single-transaction ` +
		`"${MYSQL_DATABASE:-$MARIADB_DATABASE}"`,
	// Without a name it takes every database but local and config.
	mongoEngine: `mongodump --quiet --archive`,
}

// engineFamily maps the engine names of the recipe to the dump scripts.
func engineFamily(engine string) string {
	switch engine {
	case "postgresql", "postgres":
		return "postgres"
	case "mysql", "mariadb":
		return "mysql"
	default:
		return engine
	}
}

// Dump returns the data of the database of the running system, as dumpScripts prints it.
func (x ExecDocker) Dump(ctx context.Context, project, composeFile, projectDir string, db Database) ([]byte, error) {
	script, ok := dumpScripts[engineFamily(db.Engine)]
	if !ok {
		return nil, fmt.Errorf("pack: the data template supports postgresql, mysql, mariadb and mongodb, not %q",
			db.Engine)
	}
	compose := []string{"compose", "-p", project, "-f", composeFile, "--project-directory", projectDir}
	ps, err := x.run(ctx, nil, append(compose, "ps", "-q", db.Service)...)
	if err != nil || len(bytes.TrimSpace(ps)) == 0 {
		return nil, fmt.Errorf("%w: %s (run bunji generate --keep-running, then bunji package)", ErrNotRunning,
			db.Service)
	}
	out, err := x.run(ctx, nil, append(compose, "exec", "-T", db.Service, "sh", "-c", script)...)
	if err != nil {
		return nil, fmt.Errorf("pack: dump %s: %w", db.Service, err)
	}
	return out, nil
}

func (p Project) args(rest ...string) []string {
	return append([]string{"compose", "-p", p.Name, "-f", p.File}, rest...)
}

// Up starts the project and waits for its services to be running and healthy. A service that changes starts with empty
// volumes: the database of a new version loads the data of its package, not the ones of the version before.
func (x ExecDocker) Up(ctx context.Context, p Project, wait time.Duration) error {
	secs := strconv.Itoa(int(wait.Seconds()))
	_, err := x.run(ctx, p.Env, p.args("up", "-d", "--remove-orphans", "--renew-anon-volumes",
		"--wait", "--wait-timeout", secs)...)
	return err
}

// Status lists the services of the project with their state and health.
func (x ExecDocker) Status(ctx context.Context, p Project) ([]ServiceState, error) {
	out, err := x.run(ctx, p.Env, p.args("ps", "-a", "--format", "{{.Service}}\t{{.State}}\t{{.Health}}")...)
	if err != nil {
		return nil, err
	}
	var states []ServiceState
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			continue
		}
		s := ServiceState{Service: f[0], State: f[1]}
		if len(f) > 2 {
			s.Health = f[2]
		}
		states = append(states, s)
	}
	return states, nil
}

// Logs returns the logs of one service.
func (x ExecDocker) Logs(ctx context.Context, p Project, service string) ([]byte, error) {
	return x.run(ctx, p.Env, p.args("logs", "--no-color", service)...)
}

// Exec runs a command in a service and returns its output.
func (x ExecDocker) Exec(ctx context.Context, p Project, service string, args ...string) ([]byte, error) {
	return x.run(ctx, p.Env, p.args(append([]string{"exec", "-T", service}, args...)...)...)
}

// Down removes the containers and networks of a compose project, keeping its volumes; compose finds them by
// their labels, so it needs no compose file.
func (x ExecDocker) Down(ctx context.Context, project string) error {
	_, err := x.run(ctx, nil, "compose", "-p", project, "down")
	return err
}

// ReplicaDockerfile builds the image of bunji-replica from its static binary; wget answers the healthcheck.
const ReplicaDockerfile = `FROM alpine:3.20
COPY bunji-replica /usr/local/bin/bunji-replica
ENTRYPOINT ["/usr/local/bin/bunji-replica"]
`

// BuildReplica builds the image tag from the bunji-replica binary.
func (x ExecDocker) BuildReplica(ctx context.Context, binary, tag string) error {
	dir, err := os.MkdirTemp("", "bunji-replica-image-")
	if err != nil {
		return fmt.Errorf("pack: temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := copyFile(binary, filepath.Join(dir, "bunji-replica")); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Join(dir, "bunji-replica"), 0o755); err != nil {
		return fmt.Errorf("pack: chmod: %w", err)
	}
	if err := writeFile(filepath.Join(dir, "Dockerfile"), []byte(ReplicaDockerfile)); err != nil {
		return err
	}
	_, err = x.run(ctx, nil, "build", "-q", "-t", tag, dir)
	return err
}

// AddFiles builds an image from ref with the files, readable by any user of the container, and returns its ID.
func (x ExecDocker) AddFiles(ctx context.Context, ref string, files []ImageFile) (string, error) {
	dir, err := os.MkdirTemp("", "bunji-image-files-")
	if err != nil {
		return "", fmt.Errorf("pack: temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	// BuildKit finds a local image by its name, not by its ID.
	dockerfile := "FROM " + ref + "\n"
	for i, f := range files {
		name := "file" + strconv.Itoa(i)
		if err := copyFile(f.Source, filepath.Join(dir, name)); err != nil {
			return "", err
		}
		if err := share(filepath.Join(dir, name), sharedFileMode); err != nil {
			return "", err
		}
		instruction := "COPY "
		if f.Archive {
			instruction = "ADD " // which extracts it
		}
		dockerfile += instruction + name + " " + f.Path + "\n"
	}
	if err := writeFile(filepath.Join(dir, "Dockerfile"), []byte(dockerfile)); err != nil {
		return "", err
	}
	// Without attestations, which carry the time, the same files give the same image.
	out, err := x.run(ctx, []string{"BUILDX_NO_DEFAULT_ATTESTATIONS=1"}, "build", "-q", dir)
	if err != nil {
		return "", err
	}
	return x.ImageID(ctx, strings.TrimSpace(string(out)))
}

// EnsureReplica returns nil when the image ref exists; otherwise it builds it from the binary that find returns.
func (x ExecDocker) EnsureReplica(ctx context.Context, ref string, find func() (string, error)) error {
	if _, err := x.ImageID(ctx, ref); err == nil {
		return nil
	}
	binary, err := find()
	if err != nil {
		return fmt.Errorf("pack: image %s is missing and bunji-replica was not found to build it: %w", ref, err)
	}
	return x.BuildReplica(ctx, binary, ref)
}

// SocketProxyImage is wollomatic/socket-proxy pinned by digest: the only service of a deployment with
// sessions that mounts the Docker socket (HU-REP-11).
const SocketProxyImage = "wollomatic/socket-proxy:1@" +
	"sha256:fead157c4de4092461267092be49c993c2e6dd296a54c89ed04b8c870016b045"

// EnsureImage pulls ref when it is not a local image.
func (x ExecDocker) EnsureImage(ctx context.Context, ref string) error {
	if _, err := x.ImageID(ctx, ref); err == nil {
		return nil
	}
	if _, err := x.run(ctx, nil, "pull", "--quiet", ref); err != nil {
		return fmt.Errorf("pack: pull %s: %w", ref, err)
	}
	return nil
}
