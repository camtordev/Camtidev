// Package agent is the explainer agent of the replica: it answers the questions of a client about
// the system using only the system model (ADR-009).
//
// A question goes to the LLM gateway with the data of the current screen, the selected element and
// the features that match the question, always delimited as JSON data (HU-AGE-08). The model answers
// with structured output; it may call read-only tools that are the queries of model.Query. Every
// claim of an answer must reference IDs that exist in the model; otherwise the whole answer is
// replaced by an abstention (HU-AGE-04). A guide is computed from the shortest path of the model
// graph, so every step highlights an element of the model (HU-AGE-01).
package agent
