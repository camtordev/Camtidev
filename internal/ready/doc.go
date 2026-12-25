// Package ready leaves the running application ready to be used (D-25): every test user signs in. A browser says
// whether each one does; when one does not, a language model looks at the project, proposes commands that run inside
// the closed containers of the sandbox, and the browser checks again. The model only proposes: what counts is that the
// login works.
//
// The commands never run on the machine of the dev nor touch the source, they are kept in the report so they can be
// reviewed, and they run again when a run is resumed.
package ready
