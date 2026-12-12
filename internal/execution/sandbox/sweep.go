package sandbox

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Sweep removes every container, network and volume that carries the bunji.run label of a run that keep rejects:
// what a crashed or killed run left behind (CA-EJE-09.3). It returns the run IDs it cleaned.
func Sweep(ctx context.Context, cmd Commander, keep func(runID string) bool) ([]string, error) {
	out, err := cmd.Run(ctx, Cmd{Name: "docker", Args: []string{"ps", "-a", "--filter", "label=" + RunLabel,
		"--format", `{{.Label "` + RunLabel + `"}}`}})
	if err != nil {
		return nil, fmt.Errorf("sandbox: sweep: list containers: %w", err)
	}
	var cleaned []string
	var errs []error
	for _, id := range runIDs(out) {
		if keep(id) {
			continue
		}
		if err := removeRun(ctx, cmd, id); err != nil {
			errs = append(errs, err)
			continue
		}
		cleaned = append(cleaned, id)
	}
	return cleaned, errors.Join(errs...)
}

func runIDs(out string) []string {
	var ids []string
	for _, l := range strings.Split(out, "\n") {
		if l = strings.TrimSpace(l); l != "" && !slices.Contains(ids, l) {
			ids = append(ids, l)
		}
	}
	slices.Sort(ids)
	return ids
}

// removeRun deletes what carries the label of one run; containers first, since they hold the networks and volumes.
func removeRun(ctx context.Context, cmd Commander, id string) error {
	filter := "label=" + RunLabel + "=" + id
	for _, kind := range []struct{ list, remove []string }{
		{[]string{"ps", "-aq"}, []string{"rm", "-f", "-v"}},
		{[]string{"network", "ls", "-q"}, []string{"network", "rm"}},
		{[]string{"volume", "ls", "-q"}, []string{"volume", "rm", "-f"}},
	} {
		out, err := cmd.Run(ctx, Cmd{Name: "docker", Args: append(slices.Clone(kind.list), "--filter", filter)})
		if err != nil {
			return fmt.Errorf("sandbox: sweep %s: %w", id, err)
		}
		things := strings.Fields(out)
		if len(things) == 0 {
			continue
		}
		if _, err := cmd.Run(ctx, Cmd{Name: "docker", Args: append(slices.Clone(kind.remove), things...)}); err != nil {
			return fmt.Errorf("sandbox: sweep %s: %w", id, err)
		}
	}
	return nil
}
