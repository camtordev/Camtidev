// Package springcode reads from the source of a Spring application what no annotation of a form says: which routes ask
// for a session or a permission (the filter chain of Spring Security and the annotations of its methods) and the rules
// that a controller or a service checks by hand, such as a password that must match its confirmation or an email that
// nobody has. Both need more than one file, so the declarative adapters cannot read them. What the code leaves in doubt
// is not claimed (HU-ANA-03, HU-ANA-04).
package springcode
