package explore

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-EXP-01.2: a link to a photo or to a report is not one to a page of the system (Unify Store, incubator). A page
// whose address ends in its own extension is.
func TestEXP01_2_LinkToAFile(t *testing.T) {
	base, err := url.Parse("http://app.test")
	require.NoError(t, err)
	for href, page := range map[string]bool{"/media/photo1.png": false, "/reports/2026.PDF?x=1": false,
		"/export.csv": false, "/about.html": true, "/login.php": true,
		"/users/ana.lopez": true, "/products/1.5": true} {
		_, ok := linkTarget(base, href)
		assert.Equal(t, page, ok, href)
	}
}
