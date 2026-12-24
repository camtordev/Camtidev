package adapter

// Adapter is the rules of one framework.
type Adapter struct {
	// ID names the adapter; it is also the name of its folder.
	ID string `yaml:"id"`
	// Version is the version of the adapter.
	Version int `yaml:"version"`
	// Frameworks are the frameworks of the stack report this adapter applies to.
	Frameworks []string `yaml:"frameworks"`
	// Language is the grammar of its queries: php, java, javascript, typescript or tsx.
	Language string `yaml:"language"`
	// Maps are the translation tables that facts name with the map filter, such as the rule names of the
	// framework to the rule kinds of the model. The key "*" is the value for a name that is not listed.
	Maps map[string]map[string]string `yaml:"maps"`
	// Queries are the tree-sitter queries with how to turn their matches into facts.
	Queries []Query `yaml:"queries"`
	// Introspection, when present, is how the running framework lists its routes (HU-ANA-02).
	Introspection *Introspection `yaml:"introspection"`
	// Origin is OriginEmbedded or OriginUser; the loader fills it.
	Origin string `yaml:"-"`
}

// Introspection is the command of the running framework that lists its routes, and the parser of its output.
type Introspection struct {
	// Command runs in the container of the component, such as ["php", "artisan", "route:list", "--json"].
	Command []string `yaml:"command"`
	// Endpoint is an HTTP path that lists the routes; no parser reads one yet.
	Endpoint string `yaml:"endpoint"`
	// Parser names the reader of the output, such as laravel-routes.
	Parser string `yaml:"parser"`
	// StartsApplication says that the command runs the whole program again, with what it does to its database when it
	// starts, so it must run before the test data exists.
	StartsApplication bool `yaml:"starts_application"`
}

// Query is one tree-sitter query of an adapter.
type Query struct {
	// ID names the query inside the adapter.
	ID string `yaml:"id"`
	// File is the .scm file of the query, in the folder of the adapter.
	File string `yaml:"file"`
	// Source is the content of File; the loader fills it.
	Source string `yaml:"-"`
	// AppliesTo are the globs, relative to the folder of the component, of the files the query reads. "**"
	// matches any number of folders.
	AppliesTo []string `yaml:"applies_to"`
	// Scope names the enclosing node whose name qualifies a fact: its text is the variable "scope".
	Scope *Scope `yaml:"scope"`
	// Group joins the matches that share one node: the capture named here is the element, and Attrs says which
	// captures are its attributes (JSX attributes). Facts of a grouped query are built once per element.
	Group string `yaml:"group"`
	// Attrs names the captures that hold the name and the value of an attribute of the group.
	Attrs *Attrs `yaml:"attrs"`
	// Facts are the facts every match (or group) produces.
	Facts []Fact `yaml:"facts"`
}

// Scope finds the nearest ancestor of a capture with a node type and reads one of its fields.
type Scope struct {
	// From is the capture to start from.
	From string `yaml:"from"`
	// Type is the node type of the ancestor, such as class_declaration.
	Type string `yaml:"type"`
	// Field is the field of the ancestor that holds the name, such as name.
	Field string `yaml:"field"`
}

// Attrs names the captures of an attribute.
type Attrs struct {
	// Name is the capture with the name of the attribute.
	Name string `yaml:"name"`
	// Value is the capture with its value; an attribute without a value (required) has none.
	Value string `yaml:"value"`
}

// Fact is the template of a fact. Subject, Predicate and Value are texts with {variable|filter} holes: the
// variables are the captures, "scope", and "attr.<name>" in a grouped query. A fact whose hole has no value is
// not produced.
type Fact struct {
	Subject   string `yaml:"subject"`
	Predicate string `yaml:"predicate"`
	Value     string `yaml:"value"`
	// Line is the capture whose line is the evidence; empty means the first capture of the match.
	Line string `yaml:"line"`
	// When is a template, such as "{attr.type}", and Is the text it must render to for the fact to be produced;
	// without When the fact is always produced.
	When string `yaml:"when"`
	Is   string `yaml:"is"`
	// Needs lists variables that must exist for the fact to be produced, besides the ones its templates use.
	Needs []string `yaml:"needs"`
	// Split makes one fact per piece of a variable.
	Split *Split `yaml:"split"`
	// Derive is another fact produced with this one under a condition (a "required" rule also says the field is
	// required).
	Derive *Derive `yaml:"derive"`
}

// Split cuts a variable at a separator and makes one fact per non-empty piece, each with the variable replaced.
type Split struct {
	Var string `yaml:"var"`
	Sep string `yaml:"sep"`
}

// Derive is a second fact with the same subject and evidence, produced when a template renders to a given text.
type Derive struct {
	// When is a template, such as "{rule|kind|lower}", compared with Is.
	When string `yaml:"when"`
	// Is is the text that triggers the derived fact.
	Is string `yaml:"is"`
	// Predicate and Value are the derived fact; Value is a plain text.
	Predicate string `yaml:"predicate"`
	Value     string `yaml:"value"`
}
