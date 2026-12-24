package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EJE-03.3: the failures that only Python 2 explains are told apart from the ones that a recipe can fix (Blog_mini).
func TestPython2(t *testing.T) {
	for log, want := range map[string]bool{
		"  File \"views.py\", line 3\n    reload(sys)\nNameError: name 'reload' is not defined": true,
		"SyntaxError: Missing parentheses in call to 'print'. Did you mean print(...)?":         true,
		"ModuleNotFoundError: No module named 'urllib2'":                                        true,
		"ModuleNotFoundError: No module named 'urllib3'":                                        false,
		"NameError: name 'config' is not defined":                                               false,
	} {
		assert.Equal(t, want, python2.MatchString(log), log)
	}
}
