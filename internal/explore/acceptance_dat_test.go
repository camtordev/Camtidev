//go:build acceptance

package explore_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/camtidev/internal/explore"
	"github.com/camtordev/camtidev/internal/seed"
)

// T-DAT-04.2 (deferred by D-04 until the exploration existed): the login through the real
// interface works with each test user. F-LAR needs GitHub for composer (BL-001) and F-RS needs
// Maven Central from Java (BL-002), so their variants run in CI; F-DEMO runs everywhere.

// loginsThroughUI explores only the login of each user: the state cap stops the walk right after.
func loginsThroughUI(t *testing.T, name string, roles []seed.Role) {
	t.Helper()
	f := start(t, name)
	users := seedUsers(t, f, roles)
	require.Len(t, users, len(roles))
	res := exploreFixture(t, f, explore.Input{Roles: users, Limits: explore.Limits{MaxStates: 2 * len(roles)}})
	require.Len(t, res.Report.Logins, len(roles))
	for _, l := range res.Report.Logins {
		assert.True(t, l.OK, "%s (%s): %s", l.Role, l.Login, l.Error)
	}
}

// TestDAT04_2_LoginThroughUIFDemo: both users of F-DEMO log in through the form.
func TestDAT04_2_LoginThroughUIFDemo(t *testing.T) {
	loginsThroughUI(t, "f-demo", demoRoles())
}

// TestDAT04_2_LoginThroughUIFLar: the users created by the seed stage in F-LAR, one with generated
// and one with declared password, log in through the Blade form.
func TestDAT04_2_LoginThroughUIFLar(t *testing.T) {
	loginsThroughUI(t, "f-lar", []seed.Role{
		{Name: "admin", Users: []seed.User{{Login: "qa-admin@f-lar.test"}}},
		{Name: "staff", Users: []seed.User{{Login: "qa-staff@f-lar.test", Password: "Staff-Pass-1"}}},
	})
}

// TestDAT04_2_LoginThroughUIFRs: the users of the DataSeeder of F-RS log in through the React form.
func TestDAT04_2_LoginThroughUIFRs(t *testing.T) {
	loginsThroughUI(t, "f-rs", []seed.Role{
		{Name: "ADMIN", Users: []seed.User{{Login: "admin@f-rs.test", Password: "password"}}},
		{Name: "STAFF", Users: []seed.User{{Login: "staff@f-rs.test", Password: "password"}}},
	})
}
