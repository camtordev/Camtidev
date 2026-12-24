package cascade

import (
	"errors"
	"regexp"
)

// ErrPython2 reports an application written for Python 2. No recipe can start it: Railpack builds only Python 3, and
// the source code is never changed.
var ErrPython2 = errors.New("cascade: the application is written for Python 2, which Railpack does not build")

// python2 matches the errors of Python 3 when it runs code of Python 2, and only those: names and modules that
// Python 3 removed, and the print statement.
var python2 = regexp.MustCompile(
	`NameError: name '(?:reload|unicode|raw_input|xrange|basestring|unichr)' is not ` +
		`defined|` +
		`SyntaxError: Missing parentheses in call to '(?:print|exec)'|` +
		`(?:ModuleNotFoundError|ImportError): No module named '?` +
		`(?:urllib2|urlparse|ConfigParser|StringIO|cPickle|Queue)\b`)
