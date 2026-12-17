// Package regen updates an analysis after a new commit (HU-REG-01 to HU-REG-04): it finds the previous
// analysis of the repository, decides which screens a change affects from the evidence of the previous
// model, keeps the entities of the other screens, and reports what changed between the two models.
package regen
