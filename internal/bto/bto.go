// Package bto reads, writes and validates the brain of a web system (format bto/2, docs/bto2/ESPECIFICACION.md).
//
// A .bto file is a ZIP with one JSON record per line, so any language can read it. It uses the standard library only.
package bto

// Format is the value of Manifest.Format.
const Format = "bto/2"

// Kinds are the kinds of record, in the order they are read.
var Kinds = []string{"role", "screen", "state", "element", "field", "rule", "action", "task"}

// Status tells how a record is known.
type Status string

// The states of a record.
const (
	Both     Status = "both"     // Both means seen in the code and working.
	Code     Status = "code"     // Code means seen only in the code.
	App      Status = "app"      // App means seen only in the running application.
	AI       Status = "ai"       // AI means proposed by the LLM.
	Conflict Status = "conflict" // Conflict means the code and the application disagree.
)

// Source says where a record comes from.
type Source struct {
	From    string `json:"from"`              // From is "code", "app" or "ai".
	Ref     string `json:"ref,omitempty"`     // Ref is "path:line".
	Capture string `json:"capture,omitempty"` // Capture is a file of captures/.
	Box     []int  `json:"box,omitempty"`     // Box is x, y, width and height in the capture.
	Model   string `json:"model,omitempty"`   // Model is the LLM that proposed the record.
}

// Text is a text written by the LLM or by the developer.
type Text struct {
	Text   string `json:"text"`
	Status Status `json:"status"`
}

// Step is one step of a task: the element to press or the field to fill.
type Step struct {
	On string `json:"on"`
}

// Record is one fact of the map. Each kind uses the fields that the specification lists for it.
type Record struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Status Status   `json:"status"`
	Src    []Source `json:"src"`

	Name    string `json:"name,omitempty"`
	Title   string `json:"title,omitempty"`
	Label   string `json:"label,omitempty"`
	Type    string `json:"type,omitempty"`
	Route   string `json:"route,omitempty"`
	Method  string `json:"method,omitempty"`
	Purpose *Text  `json:"purpose,omitempty"`
	// Refuses are the messages that a form of the screen gave when it was not taken, and that belong to no field.
	Refuses  []string          `json:"refuses,omitempty"`
	Shows    []string          `json:"shows,omitempty"` // Shows are the headings and the columns of a screen.
	Guards   []string          `json:"guards,omitempty"`
	Access   map[string]string `json:"access,omitempty"`
	Screen   string            `json:"screen,omitempty"`
	State    string            `json:"state,omitempty"`
	OpenedBy string            `json:"opened_by,omitempty"`
	Role     string            `json:"role,omitempty"`
	Roles    []string          `json:"roles,omitempty"`
	GoesTo   string            `json:"goes_to,omitempty"`
	Submits  string            `json:"submits,omitempty"`
	Confirms bool              `json:"confirms,omitempty"`
	Fills    []string          `json:"fills,omitempty"` // Fills are the fields that a button sends.
	Options  []string          `json:"options,omitempty"`
	Field    string            `json:"field,omitempty"`
	Value    string            `json:"value,omitempty"`
	ValueApp string            `json:"value_app,omitempty"`
	Message  string            `json:"message,omitempty"`
	Uses     []string          `json:"uses,omitempty"`
	Codes    []int             `json:"codes,omitempty"`
	Then     []string          `json:"then,omitempty"`
	ShownIn  []string          `json:"shown_in,omitempty"`
	Steps    []Step            `json:"steps,omitempty"`
	Checked  string            `json:"checked,omitempty"`
}

// Coverage counts the screens by source.
type Coverage struct {
	Screens  int `json:"screens"`
	Both     int `json:"both"`
	OnlyCode int `json:"only_code"`
	OnlyApp  int `json:"only_app"`
}

// LLMUse records what the LLM was allowed to see and what Bunji rejected.
type LLMUse struct {
	Level    string   `json:"level"`
	Model    string   `json:"model,omitempty"`
	Sent     int      `json:"sent_bytes"`
	Rejected []string `json:"rejected,omitempty"`
}

// Manifest describes the whole file.
type Manifest struct {
	Format   string            `json:"format"`
	Name     string            `json:"name"`
	Lang     string            `json:"lang,omitempty"`
	Stacks   []string          `json:"stacks,omitempty"`
	Sources  map[string]bool   `json:"sources"`
	Coverage Coverage          `json:"coverage"`
	LLM      LLMUse            `json:"llm"`
	Missing  []string          `json:"missing,omitempty"` // Missing says in words what the brain could not learn.
	Files    map[string]string `json:"files"`
}

// Brain is a .bto in memory.
type Brain struct {
	Manifest Manifest
	Records  []Record
	Captures map[string][]byte
}

// ByID indexes the records.
func (b *Brain) ByID() map[string]*Record {
	m := make(map[string]*Record, len(b.Records))
	for i := range b.Records {
		m[b.Records[i].ID] = &b.Records[i]
	}
	return m
}

// Of returns the records of one kind.
func (b *Brain) Of(kind string) []Record {
	var out []Record
	for _, r := range b.Records {
		if r.Kind == kind {
			out = append(out, r)
		}
	}
	return out
}
