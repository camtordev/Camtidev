package archtest

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// File is a file of the repository considered by the length rule.
type File struct {
	// Path is slash-separated and relative to the repository root.
	Path string
	// Content is the full file content.
	Content []byte
}

// CheckFileLengths returns a finding for every checked file longer than
// MaxFileLines. A file is checked when its extension is .ts, .tsx, .yaml or
// .yml, it is not under an excluded directory and it is not generated.
func CheckFileLengths(files []File) []Finding {
	var findings []Finding
	for _, f := range files {
		if !isLengthChecked(f.Path) || isGenerated(f.Content) {
			continue
		}
		lines := countLines(f.Content)
		if lines <= MaxFileLines {
			continue
		}
		findings = append(findings, Finding{
			Rule:    RuleFileLength,
			Subject: f.Path,
			Detail:  strconv.Itoa(lines) + " lines, limit " + strconv.Itoa(MaxFileLines),
		})
	}
	sortFindings(findings)
	return findings
}

// CollectFiles walks fsys and returns the files the length rule checks,
// skipping excluded directories without descending into them.
func CollectFiles(fsys fs.FS) ([]File, error) {
	var files []File
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if name != "." && isExcludedDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !isLengthChecked(name) {
			return nil
		}
		content, err := fs.ReadFile(fsys, name)
		if err != nil {
			return err
		}
		files = append(files, File{Path: name, Content: content})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("archtest: collect files: %w", err)
	}
	return files, nil
}

// isLengthChecked reports whether the length rule applies to the
// slash-separated path p.
func isLengthChecked(p string) bool {
	switch path.Ext(p) {
	case ".ts", ".tsx", ".yaml", ".yml":
	default:
		return false
	}
	dirs := strings.Split(path.Dir(p), "/")
	for _, dir := range dirs {
		if isExcludedDir(dir) {
			return false
		}
	}
	return true
}

// isExcludedDir reports whether a directory with this name is outside the
// length rule: the exceptions of the specification (testdata, schemas,
// spikes) plus dependency, VCS and tool directories that are not product code.
func isExcludedDir(name string) bool {
	switch name {
	case "testdata", "schemas", "spikes", "node_modules", ".git", ".claude":
		return true
	default:
		return false
	}
}

// isGenerated reports whether content starts with a comment block containing
// the "Code generated ... DO NOT EDIT." marker. Only the leading block of
// blank and comment lines is inspected.
func isGenerated(content []byte) bool {
	for _, raw := range bytes.Split(content, []byte("\n")) {
		line := strings.TrimSpace(string(raw))
		if line == "" {
			continue
		}
		text, isComment := commentText(line)
		if !isComment {
			return false
		}
		if strings.HasPrefix(text, "Code generated ") && strings.Contains(text, " DO NOT EDIT.") {
			return true
		}
	}
	return false
}

// commentText returns the text of a trimmed TypeScript or YAML comment line
// without its comment marker, and false when the line is not a comment.
func commentText(line string) (string, bool) {
	for _, marker := range []string{"//", "/*", "#", "*"} {
		if text, found := strings.CutPrefix(line, marker); found {
			return strings.TrimSpace(text), true
		}
	}
	return "", false
}

// countLines counts every line, including blank and comment lines; a final
// line without a trailing newline also counts.
func countLines(content []byte) int {
	lines := bytes.Count(content, []byte("\n"))
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}
