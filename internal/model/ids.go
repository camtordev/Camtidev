package model

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// ID prefixes of the entities.
const (
	PrefixComponent   = "cmp_"
	PrefixRole        = "rol_"
	PrefixScreen      = "scr_"
	PrefixState       = "stt_"
	PrefixElement     = "elm_"
	PrefixField       = "fld_"
	PrefixRule        = "rul_"
	PrefixAction      = "act_"
	PrefixTransition  = "trn_"
	PrefixFlow        = "flw_"
	PrefixIntegration = "int_"
	PrefixEvidence    = "evd_"
	PrefixFact        = "fct_"
	PrefixDiscrepancy = "dsc_"
)

// idHexLen is how many hexadecimal characters of the SHA-256 follow the prefix.
const idHexLen = 12

// keySep separates the parts of a natural key; it cannot appear in routes, names or values.
const keySep = "\x1f"

// newID returns prefix plus the first 12 hex characters of the SHA-256 of the natural key.
func newID(prefix string, parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, keySep)))
	return prefix + hex.EncodeToString(sum[:])[:idHexLen]
}

// ComponentID is the ID of the component at path.
func ComponentID(path string) string { return newID(PrefixComponent, path) }

// RoleID is the ID of the role with that name.
func RoleID(name string) string { return newID(PrefixRole, name) }

// ScreenID is the ID of the screen with that route pattern and HTTP method.
func ScreenID(route, method string) string {
	return newID(PrefixScreen, route, strings.ToUpper(method))
}

// StateID is the ID of the state of a screen with that kind and fingerprint.
func StateID(screen string, kind StateKind, fingerprint string) string {
	return newID(PrefixState, screen, string(kind), fingerprint)
}

// ElementID is the ID of the element of a state by accessible role, accessible name and ordinal.
func ElementID(state, accessibleRole, accessibleName string, ordinal int) string {
	return newID(PrefixElement, state, accessibleRole, accessibleName, strconv.Itoa(ordinal))
}

// FieldID is the ID of the field with that name on a screen.
func FieldID(screen, name string) string { return newID(PrefixField, screen, name) }

// RuleID is the ID of the rule of a field with that kind and parameters.
func RuleID(field string, kind RuleKind, params []string) string {
	return newID(PrefixRule, field, string(kind), strings.Join(params, ","))
}

// ActionID is the ID of the action of that kind on an element.
func ActionID(element string, kind ActionKind) string {
	return newID(PrefixAction, element, string(kind))
}

// TransitionID is the ID of the transition from a state through an action to a state for a role.
func TransitionID(from, action, to, role string) string {
	return newID(PrefixTransition, from, action, to, role)
}

// FlowID is the ID of the flow of a role through that ordered sequence of transitions.
func FlowID(role string, transitions []string) string {
	return newID(PrefixFlow, role, strings.Join(transitions, ","))
}

// IntegrationID is the ID of the integration with that host and kind.
func IntegrationID(host string, kind IntegrationKind) string {
	return newID(PrefixIntegration, host, string(kind))
}

// EvidenceID is the ID of the evidence of that kind and reference.
func EvidenceID(kind EvidenceKind, ref string) string {
	return newID(PrefixEvidence, string(kind), ref)
}

// FactID is the ID of the fact with that subject, predicate, value and origin.
func FactID(subject, predicate, value string, origin Origin) string {
	return newID(PrefixFact, subject, predicate, value, string(origin))
}

// DiscrepancyID is the ID of the discrepancy among those facts, in any order.
func DiscrepancyID(facts []string) string { return newID(PrefixDiscrepancy, sortedJoin(facts)) }

// sortedJoin joins a set of IDs in sorted order.
func sortedJoin(ids []string) string {
	sorted := slices.Clone(ids)
	slices.Sort(sorted)
	return strings.Join(sorted, ",")
}
