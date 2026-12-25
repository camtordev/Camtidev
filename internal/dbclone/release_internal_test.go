package dbclone

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-04.1: a restoration that waits for the application is released, and one that does not wait touches no
// connection (cbt-flask).
func TestEXP04_1_RestorationThatWaits(t *testing.T) {
	held, released := make(chan struct{}), 0
	err := releasing(context.Background(), time.Millisecond, func() error {
		<-held
		return nil
	}, func(context.Context) {
		if released++; released == 2 {
			close(held)
		}
	})
	require.NoError(t, err)
	assert.GreaterOrEqual(t, released, 2)

	broken := errors.New("broken")
	err = releasing(context.Background(), time.Hour, func() error { return broken },
		func(context.Context) { t.Error("nothing waits") })
	assert.ErrorIs(t, err, broken)
}
