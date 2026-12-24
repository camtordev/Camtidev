package ingest

import (
	"context"
	"encoding/json"
	"os"
	"time"
)

// commitDate returns the date of the last commit up to sha that changes the project itself, and not only its texts or
// the folder of Bunji, which is added long after. Without one it is the date of sha, and when it cannot be read it is
// empty: nothing of the identity depends on it. A history that was cut gives the date where it starts.
func commitDate(ctx context.Context, repo git, sha string) string {
	args := []string{"log", "-1", "--format=%cI", sha}
	date, err := repo.line(ctx, append(args, "--", ".", ":(exclude).bunji", ":(exclude,glob)**/*.md",
		":(exclude,glob)LICENSE*", ":(exclude).github")...)
	if err == nil && date == "" {
		date, err = repo.line(ctx, args...)
	}
	if err != nil {
		return ""
	}
	return date
}

// ReadCommitDate returns the date of the last commit of the source.json at path; zero when it is not there.
func ReadCommitDate(path string) time.Time {
	var id Identity
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &id) != nil {
		return time.Time{}
	}
	date, err := time.Parse(time.RFC3339, id.CommitDate)
	if err != nil {
		return time.Time{}
	}
	return date
}
