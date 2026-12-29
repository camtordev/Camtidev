package pypi

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
)

// PackageOf returns the package that has a module, or "" when none of the usual names has it. The usual names are the
// one of the module, and the same with the name of its framework before it, as authors do: django-admin-honeypot has
// admin_honeypot. A name is not enough, since anyone may publish one: the files of the package must have the module.
func (c *Client) PackageOf(ctx context.Context, module string) (string, error) {
	module = strings.ReplaceAll(module, "-", "_")
	plain := normal(module)
	for _, name := range []string{plain, "django-" + plain, "flask-" + plain, "python-" + plain, "py" + plain} {
		has, err := c.has(ctx, name, module)
		if err != nil {
			return "", err
		}
		if has {
			return name, nil
		}
	}
	return "", nil
}

// has reports whether the last version of a package brings a module.
func (c *Client) has(ctx context.Context, name, module string) (bool, error) {
	r, err := c.release(ctx, name, "")
	if errors.Is(err, errUnknown) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// A compiled file says it with fewer steps than the sources.
	for _, kind := range []string{"bdist_wheel", "sdist"} {
		i := slices.IndexFunc(r.Files, func(f published) bool { return f.Kind == kind && f.Size < maxWheel })
		if i < 0 {
			continue
		}
		data, err := c.get(ctx, r.Files[i].URL, maxWheel)
		if err != nil {
			return false, err
		}
		return slices.ContainsFunc(names(r.Files[i].Name, data), func(file string) bool {
			return file == module+"/__init__.py" || file == module+".py"
		}), nil
	}
	return false, nil
}

// names returns the files of a package, relative to where they are installed. It reads only their names.
func names(file string, data []byte) []string {
	var out []string
	if strings.HasSuffix(file, ".whl") {
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil
		}
		for _, f := range z.File {
			out = append(out, f.Name)
		}
		return out
	}
	unzipped, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	files := tar.NewReader(io.LimitReader(unzipped, 4*maxWheel))
	for {
		h, err := files.Next()
		if err != nil {
			return out
		}
		_, inside, _ := strings.Cut(h.Name, "/") // the sources are in a folder with the name and the version
		out = append(out, inside, strings.TrimPrefix(inside, "src/"))
	}
}
