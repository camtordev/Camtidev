package regen

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

// Changed lists the files changed in the repository at dir from the commit from to the commit to. With
// an empty to it compares with the working tree and adds the untracked files. Renames count as a removal
// and an addition, so both paths are listed.
func Changed(ctx context.Context, dir, from, to string) ([]string, error) {
	args := []string{"diff", "--name-only", "--no-renames", "-z", from}
	if to != "" {
		args = append(args, to)
	}
	files, err := git(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	if to == "" {
		untracked, err := git(ctx, dir, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		files = append(files, untracked...)
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

func git(ctx context.Context, dir string, args ...string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("regen: git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	var files []string
	for f := range strings.SplitSeq(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}
