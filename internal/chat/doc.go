// Package chat answers questions about a system from its brain, a .bto file, and nothing else.
//
// Bunji finds what the question is about, calculates the steps from the map and checks the answer. The LLM, when there
// is one, only understands the question and writes the text, from the few records that it receives; it has to name the
// ones that it used, and an answer that they do not prove becomes "I do not know". Without an LLM the same records are
// told with fixed phrases.
package chat
