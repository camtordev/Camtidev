; public function rules() { ... } of a FormRequest or a Livewire component, and not its messages or attributes
(method_declaration
  name: (name) @method
  body: (compound_statement) @rules
  (#eq? @method "rules"))

; protected $rules = [...] of a Livewire component
(property_element
  (variable_name) @property
  (array_creation_expression) @rules
  (#eq? @property "$rules"))
