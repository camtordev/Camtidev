package introspect_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/analysis/introspect"
)

// oldArtisan is an application whose route:list has no option for JSON.
type oldArtisan struct{ calls [][]string }

func (o *oldArtisan) Exec(_ context.Context, _ string, _ map[string]string, command ...string) (string, error) {
	o.calls = append(o.calls, command)
	if slices.Contains(command, "--json") {
		return `The "--json" option does not exist.`, errors.New("exit status 1")
	}
	return `[{"method":"GET|HEAD","uri":"crud","action":"App\\Http\\C@index","middleware":["web","auth"]}]`, nil
}

// HU-ANA-02: the first versions of Laravel list their routes with a script, since route:list has no option for JSON
// (crud_application).
func TestANA02_RoutesOfAnOldLaravel(t *testing.T) {
	exec := &oldArtisan{}

	res, err := introspect.New(embedded(t), exec, nil).Run(context.Background(),
		[]introspect.Component{{Name: "app", Framework: "laravel"}})

	require.NoError(t, err)
	require.GreaterOrEqual(t, len(exec.calls), 2)
	assert.Equal(t, []string{"php", "-r"}, exec.calls[1][:2])
	assert.Equal(t, introspect.OriginIntrospection, res.Report[0].Origin)
	assert.Equal(t, 1, res.Report[0].Routes)
	assert.Empty(t, res.Report[0].Error)
}
