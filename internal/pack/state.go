package pack

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// StateDocker is a Docker that copies what a running service wrote in its own files: a SQLite database, the pictures
// of its seeders. A service without a volume keeps them only in its container, and the image does not have them.
type StateDocker interface {
	// State writes to file a tar with what service changed, with paths from the root of the container, and reports
	// whether there is anything; ErrNotRunning when the service is down.
	State(ctx context.Context, project, composeFile, projectDir, service, file string) (bool, error)
}

// Folders and files that belong to the process that ran, not to the data of the application. A stale pid file even
// stops some servers from starting.
var (
	transientFolders = []string{"node_modules", "__pycache__", ".git", ".venv", "venv", "vendor", ".cache", "tmp",
		"log", "logs", "sessions"}
	transientPaths = []string{"/storage/framework/", "/bootstrap/cache/", "/.next/", "/target/"}
	transientFiles = []string{".pid", ".log", ".pyc", ".sock", ".lock"}
	sqliteFiles    = []string{".sqlite3", ".sqlite", ".db"}
	systemFolders  = []string{"/usr/", "/var/", "/root/", "/etc/", "/proc/", "/sys/", "/dev/", "/run/"}
)

// isState reports whether a changed file is data of the application whose working directory is dir.
func isState(dir, file string) bool {
	if !strings.HasPrefix(file, strings.TrimSuffix(dir, "/")+"/") || dir == "/" {
		return slices.Contains(sqliteFiles, path.Ext(file)) &&
			!slices.ContainsFunc(systemFolders, func(p string) bool { return strings.HasPrefix(file, p) })
	}
	inside := strings.TrimPrefix(file, strings.TrimSuffix(dir, "/"))
	folder := strings.Split(path.Dir(inside), "/")
	return !slices.ContainsFunc(folder, func(f string) bool { return slices.Contains(transientFolders, f) }) &&
		!slices.ContainsFunc(transientPaths, func(p string) bool { return strings.Contains(inside, p) }) &&
		!slices.Contains(transientFiles, path.Ext(file))
}

// changedState reads the output of docker diff: the files that are data of the application.
func changedState(diff, dir string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(diff, "\n") {
		kind, file, ok := strings.Cut(strings.TrimSpace(line), " ")
		if ok && (kind == "A" || kind == "C") && isState(dir, file) {
			out[strings.TrimPrefix(file, "/")] = true
		}
	}
	return out
}

// State implements StateDocker. It reads the files from outside, so the image needs no tools, and keeps their owner.
func (x ExecDocker) State(ctx context.Context, project, composeFile, projectDir, service, file string) (bool, error) {
	ps, err := x.run(ctx, nil, "compose", "-p", project, "-f", composeFile, "--project-directory", projectDir,
		"ps", "-q", service)
	id := strings.TrimSpace(string(ps))
	if err != nil || id == "" {
		return false, fmt.Errorf("%w: %s (run bunji generate --keep-running, then bunji package)", ErrNotRunning,
			service)
	}
	dir, err := x.run(ctx, nil, "inspect", "-f", "{{.Config.WorkingDir}}", id)
	if err != nil {
		return false, err
	}
	diff, err := x.run(ctx, nil, "diff", id)
	if err != nil {
		return false, err
	}
	changed := changedState(string(diff), strings.TrimSpace(string(dir)))
	if len(changed) == 0 {
		return false, nil
	}
	cmd := exec.CommandContext(ctx, "docker", "export", id)
	stream, err := cmd.StdoutPipe()
	if err != nil {
		return false, fmt.Errorf("pack: export %s: %w", service, err)
	}
	if err := cmd.Start(); err != nil {
		return false, fmt.Errorf("pack: export %s: %w", service, err)
	}
	found, err := keep(stream, changed, file)
	if err != nil {
		_ = cmd.Process.Kill()
	}
	if waited := cmd.Wait(); err == nil && waited != nil {
		err = waited
	}
	if err != nil {
		return false, fmt.Errorf("pack: files of %s: %w", service, err)
	}
	return found, nil
}

// keep writes to file the entries of the tar in r that are in wanted, and reports whether there is a file among them:
// folders alone are no data.
func keep(r io.Reader, wanted map[string]bool, file string) (found bool, err error) {
	f, err := os.OpenFile(filepath.Clean(file), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	in, out := tar.NewReader(r), tar.NewWriter(f)
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			return found, out.Close()
		}
		if err != nil {
			return false, err
		}
		if !wanted[strings.TrimSuffix(h.Name, "/")] ||
			h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir && h.Typeflag != tar.TypeSymlink {
			continue
		}
		found = found || h.Typeflag == tar.TypeReg
		if err := out.WriteHeader(h); err != nil {
			return false, err
		}
		if _, err := io.CopyN(out, in, h.Size); err != nil {
			return false, err
		}
	}
}

// componentState returns, by component, the archive in dir of what its container wrote during the run.
func componentState(ctx context.Context, src Source, dir string, d Docker) (map[string]ImageFile, error) {
	sd, ok := d.(StateDocker)
	if !ok {
		return nil, nil
	}
	files := map[string]ImageFile{}
	for _, c := range src.Components {
		file := filepath.Join(dir, c+".tar")
		found, err := sd.State(ctx, src.ComposeProject, src.ComposeFile, src.ProjectDir, c, file)
		if err != nil {
			return nil, err
		}
		if found {
			files[c] = ImageFile{Source: file, Path: "/", Archive: true}
		}
	}
	return files, nil
}

// addToImages gives each component an image with what the deployment needs and the image of the run lacks: the files
// that the application wrote and, with sessions, the hooks and the certificates (HU-EMP-01, HU-REP-02).
func addToImages(ctx context.Context, src Source, in *RenderInput, out string, d Docker) error {
	dir, err := os.MkdirTemp("", "bunji-state-")
	if err != nil {
		return fmt.Errorf("pack: temporary folder: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	state, err := componentState(ctx, src, dir, d)
	if err != nil {
		return err
	}
	add := map[string][]ImageFile{}
	for c, f := range state {
		add[c] = append(add[c], f)
	}
	mounts, err := sessionMounts(in, out)
	if err != nil {
		return err
	}
	if len(mounts) > 0 {
		add[in.Web] = append(add[in.Web], mounts...)
	}
	for _, c := range slices.Sorted(maps.Keys(add)) {
		imager, ok := d.(HookImager)
		if !ok {
			return fmt.Errorf("pack: this Docker cannot add the database hooks and other files to the image of %s", c)
		}
		svc, err := readWebService(in.System, c)
		if err != nil {
			return err
		}
		if in.Images[c], err = imager.AddFiles(ctx, svc.Image, add[c]); err != nil {
			return fmt.Errorf("pack: image of %s: %w", c, err)
		}
	}
	return nil
}
