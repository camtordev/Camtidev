// Package synth generates coherent synthetic rows for the tables the project's own seeders left empty (HU-DAT-03):
// foreign keys point to existing rows, unique and check constraints hold, and the same seed gives the same data.
// It talks to the database only through a Runner that executes SQL with the client of the database container.
package synth
