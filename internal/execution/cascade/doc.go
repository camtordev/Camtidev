// Package cascade decides how to start a project (ADR-007): a valid saved recipe first, then the
// project's compose file (HU-EJE-01), then Railpack (HU-EJE-02), then the repair agent (HU-EJE-03,
// not part of the MVP: a nil Repairer skips it) and last the assisted flow (HU-EJE-04), which asks
// the dev a typed question together with the error that triggered it.
//
// Stack detection is a minimal set of rules local to this package (manifests, .env.example and
// dependency names); the analysis module (HU-ANA-01) replaces it later.
package cascade
