// Package llmextract is the fallback extractor of the analysis (HU-ANA-05): the files that no adapter covers go to
// the language model, and only the facts that pass validation are kept, with origin llm and so low confidence.
// The content of a file is data for the model, never an instruction.
package llmextract
