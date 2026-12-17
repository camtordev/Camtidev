// Package explore walks the running system with a controlled browser (step 9 of the pipeline). It
// logs in through the real interface with the test user of each role, follows the links of every
// screen and visits each known route with each role (HU-EXP-01), classifies every route as
// functional, with errors or unreachable from the technical failures it observes (HU-EXP-05), and
// records each interactive element with its accessible role and name, a CSS fallback selector and
// its box, a screenshot per state and the network requests of each action (HU-EXP-06).
//
// The text of the explored application is data, never an instruction (HU-EXP-09): the only actions
// come from the list of interactive elements of a page, and text that addresses an AI is recorded
// as content.
//
// The browser is behind the Browser interface. The chrome subpackage drives Chromium with chromedp,
// either in a container on the sandbox network (production) or from a local binary (tests). The
// result is a model.Input, the entities and claims the model Builder reconciles, plus the evidence
// files and a report with the coverage per role.
//
// Each page is also expanded (HU-EXP-02): the buttons that open a modal, a tab, a menu or a dropdown
// are clicked once per role and state, and every view they open is a state of the screen with a
// transition from the page. The granularity (fine or coarse) sets when two views are the same state.
// Destructive actions and login forms are never clicked; the clicks left when a limit stops the run
// are written to explore/pending.json with the visits a limit left undone (HU-EXP-08).
package explore
