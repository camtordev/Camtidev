package ingest

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
)

// djangoSettings matches the settings that the entry of a Django project names.
var djangoSettings = regexp.MustCompile(`['"]DJANGO_SETTINGS_MODULE['"]\s*,\s*['"]([A-Za-z_][\w.]*)['"]`)

// manageScript is the manage.py that Django writes in every project; only the name of the settings changes.
const manageScript = `import os
import sys

if __name__ == '__main__':
    os.environ.setdefault('DJANGO_SETTINGS_MODULE', '%s')
    from django.core.management import execute_from_command_line
    execute_from_command_line(sys.argv)
`

// completeDjango writes in the copy at dir, never in the project, the manage.py of a Django project whose author did
// not publish it (ECommerceShopingWebsite), and returns its path, or "" when it is not missing.
func completeDjango(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", fmt.Errorf("ingest: open the copy: %w", err)
	}
	defer func() { _ = root.Close() }()
	entry, settings, err := djangoEntry(root)
	if err != nil {
		return "", fmt.Errorf("ingest: look for manage.py: %w", err)
	}
	target := manageOf(entry, settings)
	if target == "" {
		return "", nil
	}
	if err := root.WriteFile(target, fmt.Appendf(nil, manageScript, settings), 0o644); err != nil {
		return "", fmt.Errorf("ingest: write manage.py: %w", err)
	}
	return target, nil
}

// djangoEntry returns the first file of a Django project that names its settings, and those settings, or nothing when
// some manage.py is there.
func djangoEntry(root *os.Root) (entry, settings string, err error) {
	err = fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != "." && (d.Name() == "node_modules" || d.Name() == "site-packages" ||
			strings.HasPrefix(d.Name(), ".")):
			return fs.SkipDir
		case d.Name() == "manage.py":
			entry, settings = "", ""
			return fs.SkipAll
		case settings != "" || d.Name() != "wsgi.py" && d.Name() != "asgi.py":
			return nil
		}
		code, err := root.ReadFile(p)
		if m := djangoSettings.FindSubmatch(code); m != nil {
			entry, settings = p, string(m[1])
		}
		return err
	})
	return entry, settings, err
}

// manageOf returns where the manage.py of a project goes: in the folder from which Python finds its settings, which is
// above the one of its entry. It is "" when the entry is not in the package of the settings.
func manageOf(entry, settings string) string {
	first, _, _ := strings.Cut(settings, ".")
	for folder := path.Dir(entry); folder != "." && settings != ""; folder = path.Dir(folder) {
		if path.Base(folder) == first {
			return path.Join(path.Dir(folder), "manage.py")
		}
	}
	return ""
}
