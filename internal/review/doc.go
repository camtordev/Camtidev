// Package review applies the decisions of the dev to the system model (HU-REV-01 to HU-REV-05).
//
// The decisions live in .bunji/review.yml, validated with schemas/review.schema.json and written
// with sorted keys so that a diff in git stays clean. Applier.Apply turns the model into the
// published model: visibility, texts and messages of the dev applied, hidden screens removed with
// everything that hangs from them, and the source excerpts dropped from the evidence. Pending lists
// what the dev should look at before packaging. The package only imports model.
package review
