package documents

// Kinds of a field, as models.cjs names them.
const (
	kindString   = "string"
	kindNumber   = "number"
	kindDate     = "date"
	kindBool     = "bool"
	kindObjectID = "objectid"
	kindBuffer   = "buffer"
	kindUUID     = "uuid"
	kindObject   = "object"
	kindArray    = "array"
)

// idField is the identifier of a document.
const idField = "_id"

// field is one path of a schema. The limits of a date are milliseconds.
type field struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
	// Ref is the model an identifier points to.
	Ref        string   `json:"ref"`
	Enum       []any    `json:"enum"`
	Min        *float64 `json:"min"`
	Max        *float64 `json:"max"`
	MinLength  int      `json:"minLength"`
	MaxLength  int      `json:"maxLength"`
	Match      string   `json:"match"`
	IgnoreCase bool     `json:"ignoreCase"`
	// Default is the literal default value; one that a function computes is left out.
	Default any `json:"default"`
	// Of is the element of an array and Fields are the ones of an object.
	Of     *field  `json:"of"`
	Fields []field `json:"fields"`
}

// model is a Mongoose model. A discriminator has the Base whose collection it shares, which is Abstract: its documents
// always are of one of the discriminators.
type model struct {
	Name       string `json:"name"`
	Collection string `json:"collection"`
	Base       string `json:"base"`
	Abstract   bool   `json:"abstract"`
	View       bool   `json:"view"`
	// Expires is true when MongoDB deletes the documents by their date (sessions, codes sent by mail).
	Expires bool `json:"expires"`
	// Uniques are the paths of each unique index.
	Uniques [][]string `json:"uniques"`
	Fields  []field    `json:"fields"`
}

// id returns the identifier field, or nil.
func (m *model) id() *field {
	for i := range m.Fields {
		if m.Fields[i].Name == idField {
			return &m.Fields[i]
		}
	}
	return nil
}

// description is what models.cjs prints: the models, the identifiers each collection already has and the files that
// did not load.
type description struct {
	Error       string           `json:"error"`
	Models      []model          `json:"models"`
	Collections map[string][]any `json:"collections"`
	Errors      []string         `json:"errors"`
}

// refs returns the models that the fields point to, in order.
func refs(fields []field) []string {
	var out []string
	for i := range fields {
		f := &fields[i]
		if f.Ref != "" {
			out = append(out, f.Ref)
		}
		out = append(out, refs(f.Fields)...)
		if f.Of != nil {
			out = append(out, refs([]field{*f.Of})...)
		}
	}
	return out
}

// order returns the models with the ones they point to first. In a cycle, the first one that is reached goes last.
func order(models []model) []*model {
	byName := map[string]*model{}
	children := map[string][]string{}
	for i := range models {
		m := &models[i]
		byName[m.Name] = m
		if m.Base != "" {
			children[m.Base] = append(children[m.Base], m.Name)
		}
	}
	var out []*model
	seen := map[string]bool{}
	var visit func(name string)
	visit = func(name string) {
		m := byName[name]
		if m == nil || seen[name] {
			return
		}
		seen[name] = true
		for _, parent := range append(refs(m.Fields), children[name]...) {
			visit(parent)
		}
		out = append(out, m)
	}
	for i := range models {
		visit(models[i].Name)
	}
	return out
}
