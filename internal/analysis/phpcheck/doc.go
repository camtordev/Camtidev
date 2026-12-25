// Package phpcheck reads the rules that the pages of a PHP project without a framework check by hand on what a form
// sends: a length, a value that must be there, an email, a pattern or a repeated password. A page is one script, so its
// rules belong to the form that it gets. What the code leaves in doubt is not claimed (HU-ANA-03, HU-ANA-04).
package phpcheck
