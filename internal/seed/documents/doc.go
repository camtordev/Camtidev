// Package documents fills the empty collections of an application that uses Mongoose (HU-DAT-03). A MongoDB has no
// schema to read, so two scripts run with Node in the container of the application: the first one loads its models and
// describes them, and the second one adds the documents that this package makes from that description, with the values
// of package synth. The documents of the application are never changed or deleted.
package documents
