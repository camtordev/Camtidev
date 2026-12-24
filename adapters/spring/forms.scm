; public String add(@Valid PerfumeRequest perfume): Spring validates the object before it runs the method
(method_declaration
  parameters: (formal_parameters
    (formal_parameter
      (modifiers [(marker_annotation name: (identifier) @ann) (annotation name: (identifier) @ann)])
      type: (type_identifier) @form))
  (#any-of? @ann "Valid" "Validated")) @action
