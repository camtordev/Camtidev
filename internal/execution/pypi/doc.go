// Package pypi asks the index of Python what a project does not say: which version of Python the packages that it fixes
// were published for, and which package has a module that nothing names. The answers come from what each author
// published, so no list of packages is kept by hand, and nothing that is downloaded is ever run.
package pypi
