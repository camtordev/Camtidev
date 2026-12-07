; @NotBlank, @Email, @NotNull ... without arguments (marker annotations) or with only a message
(field_declaration
  (modifiers
    [
      (marker_annotation name: (identifier) @ann)
      (annotation name: (identifier) @ann)
    ])
  declarator: (variable_declarator name: (identifier) @field)
  (#any-of? @ann "NotBlank" "NotNull" "NotEmpty" "Email")) @decl

; @Size(max = 100), @Size(min = 1)
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (_) @value))))
  declarator: (variable_declarator name: (identifier) @field)
  (#eq? @ann "Size")
  (#any-of? @key "min" "max")) @sized

; @Pattern(regexp = "...")
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (string_literal (string_fragment) @value)))))
  declarator: (variable_declarator name: (identifier) @field)
  (#eq? @ann "Pattern")
  (#eq? @key "regexp")) @patterned
