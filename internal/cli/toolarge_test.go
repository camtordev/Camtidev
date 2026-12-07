package cli

import (
	"errors"
	"testing"

	"github.com/camtordev/camtidev/internal/ingest"
	"github.com/stretchr/testify/require"
)

// TestING04_2_TooLargeErrorShowsBothSizes covers the CLI half of T-ING-04.2 (CA-ING-04.2).
func TestING04_2_TooLargeErrorShowsBothSizes(t *testing.T) {
	err := generateError("p", "", "", &ingest.SizeError{Size: 7 << 20, Limit: 5 << 20})
	var ue *UserError
	require.True(t, errors.As(err, &ue))
	require.Equal(t, keyRepoTooLarge, ue.Key)
	require.Equal(t, []any{int64(7), int64(5)}, ue.Args)
}
