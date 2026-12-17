package regen

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// IndexFileName is the index of the analyses of each repository, next to the workspaces.
const IndexFileName = "index.json"

// Entry is one analysis of a repository.
type Entry struct {
	SHA string `json:"sha"`
	Key string `json:"key"`
}

// Index lists, per normalized repository, its analyses in the order they finished: <cache>/bunji/index.json.
type Index struct {
	path string
}

// OpenIndex returns the index in the folder of the workspaces; cacheDir is the user cache folder.
func OpenIndex(cacheDir func() (string, error)) (Index, error) {
	base, err := cacheDir()
	if err != nil {
		return Index{}, fmt.Errorf("regen: user cache dir: %w", err)
	}
	return Index{path: filepath.Join(base, "bunji", IndexFileName)}, nil
}

// Previous returns the last analysis of repo with a key other than key.
func (i Index) Previous(repo, key string) (Entry, bool, error) {
	all, err := i.read()
	if err != nil {
		return Entry{}, false, err
	}
	list := all[repo]
	for k := len(list) - 1; k >= 0; k-- {
		if list[k].Key != key {
			return list[k], true, nil
		}
	}
	return Entry{}, false, nil
}

// Record adds the analysis e of repo as the newest one.
func (i Index) Record(repo string, e Entry) error {
	all, err := i.read()
	if err != nil {
		return err
	}
	list := slices.DeleteFunc(all[repo], func(x Entry) bool { return x.Key == e.Key })
	all[repo] = append(list, e)
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return fmt.Errorf("regen: encode index: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(i.path), 0o750); err != nil {
		return fmt.Errorf("regen: create index folder: %w", err)
	}
	tmp := i.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("regen: write index: %w", err)
	}
	if err := os.Rename(tmp, i.path); err != nil {
		return fmt.Errorf("regen: write index: %w", err)
	}
	return nil
}

func (i Index) read() (map[string][]Entry, error) {
	all := map[string][]Entry{}
	data, err := os.ReadFile(i.path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, fmt.Errorf("regen: read index: %w", err)
	}
	if err := json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("regen: decode index: %w", err)
	}
	return all, nil
}
