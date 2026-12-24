// Package sqldump finds the SQL files with which a project creates its database, chooses the ones to load and rewrites
// them so that they only touch the database of the sandbox. The files are data of the analyzed project: nothing in them
// runs outside the client of that database.
package sqldump
