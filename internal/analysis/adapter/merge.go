package adapter

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"strings"
	"testing/fstest"
)

// Origin of an adapter: shipped in the binary or put by the user (CA-ANA-06.1).
const (
	OriginEmbedded = "embedded"
	OriginUser     = "user"
)

// Loaded is the result of loading the adapters of the binary and of the user folder.
type Loaded struct {
	// Adapters are the adapters that loaded, sorted by id.
	Adapters []Adapter
	// Problems are the ones that did not; the others still work (CA-ANA-06.2).
	Problems []LoadError
	// Files is the merged rules file system: the stack rules of the detector and the adapter folders.
	Files fs.FS
}

// LoadAll loads the adapters embedded in the binary plus the ones in userDir, without recompiling (CA-ANA-06.1).
// An adapter of the user with the id of an embedded one replaces it; the stack rules of the user folder
// ("stack/*.yaml") are merged by file name. A missing userDir is not an error.
func LoadAll(embedded fs.FS, userDir string) Loaded {
	merged := fstest.MapFS{}
	userIDs := map[string]bool{}
	var problems []LoadError
	user, found, err := userFS(userDir)
	if err != nil {
		problems = append(problems, LoadError{File: userDir, Reason: err.Error()})
	}
	if found {
		for _, id := range topDirs(user) {
			userIDs[id] = true
		}
	}
	copyInto(merged, embedded, userIDs)
	if found {
		copyInto(merged, user, nil)
	}
	list, errs := Load(merged)
	for i := range list {
		list[i].Origin = OriginEmbedded
		if userIDs[list[i].ID] {
			list[i].Origin = OriginUser
		}
	}
	return Loaded{Adapters: list, Problems: append(problems, errs...), Files: merged}
}

// userFS opens the user folder; found is false when there is none or it cannot be used.
func userFS(dir string) (files fs.FS, found bool, err error) {
	if dir == "" {
		return nil, false, nil
	}
	info, err := os.Stat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !info.IsDir():
		return nil, false, errors.New("not a folder")
	}
	return os.DirFS(dir), true, nil
}

func topDirs(files fs.FS) []string {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && e.Name() != "stack" {
			out = append(out, e.Name())
		}
	}
	return out
}

// copyInto copies every file of src into dst, skipping the adapter folders in skip; a file that cannot be read
// is left out.
func copyInto(dst fstest.MapFS, src fs.FS, skip map[string]bool) {
	walk := func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || skip[strings.SplitN(p, "/", 2)[0]] {
			return nil
		}
		if data, rerr := fs.ReadFile(src, p); rerr == nil {
			dst[path.Clean(p)] = &fstest.MapFile{Data: data}
		}
		return nil
	}
	if err := fs.WalkDir(src, ".", walk); err != nil {
		return
	}
}
