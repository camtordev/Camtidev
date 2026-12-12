// Package replica is the replica server: it serves the application of the dev through a reverse
// proxy, injects the agent widget and the demo indicators into every HTML page, answers the
// questions of the widget by Server-Sent Events and guards the access with revocable tokens.
//
// In the reduced MVP (D-09) there is one shared session: every client works on the same running
// application and data, with no container nor cloned database per session (HU-REP-01 to 06 are
// out of the MVP). A session here is the signed cookie a token is exchanged for (HU-REP-10).
package replica
