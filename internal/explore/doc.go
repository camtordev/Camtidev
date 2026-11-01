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
// files and a report with the coverage per role. States, modals, tabs, form probing, destructive
// actions and the LLM (HU-EXP-02, 03, 04, 07, 08) are not part of the reduced MVP; a cap on states
// and time still bounds the run.
package explore
