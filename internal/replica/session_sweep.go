package replica

import (
	"context"
	"errors"
)

// sessionLabel is on every container that the replica creates.
const sessionLabel = "bunji.session"

// Sweep removes the sessions that an earlier process of the replica left running on the network of this deployment: an
// update or a restart starts with no session, and nobody else would ever close them.
func (b *DockerBackend) Sweep(ctx context.Context) (int, error) {
	list, err := b.Docker.List(ctx, sessionLabel)
	if err != nil {
		return 0, err
	}
	removed := 0
	var errs []error
	for _, c := range list {
		info, err := b.Docker.Inspect(ctx, c.Name)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if _, ours := info.Networks[b.Network]; !ours {
			continue // of another deployment of this machine
		}
		if err := b.Destroy(ctx, c.Name); err != nil {
			errs = append(errs, err)
			continue
		}
		removed++
	}
	return removed, errors.Join(errs...)
}
