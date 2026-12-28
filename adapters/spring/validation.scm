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

; @Length(max = 255) of Hibernate Validator, the same bounds as @Size
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (_) @value))))
  declarator: (variable_declarator name: (identifier) @field)
  (#eq? @ann "Length")
  (#any-of? @key "min" "max")) @sized

; @Min(18) and @Min(value = 18, message = "...")
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @bound
      arguments: (annotation_argument_list (decimal_integer_literal) @value)))
  declarator: (variable_declarator name: (identifier) @field)
  (#any-of? @bound "Min" "Max")) @bounded
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @bound
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (decimal_integer_literal) @value))))
  declarator: (variable_declarator name: (identifier) @field)
  (#any-of? @bound "Min" "Max")
  (#eq? @key "value")) @bounded

; @Column(unique = true) of JPA: the database refuses a value that another row has
(field_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (true)))))
  declarator: (variable_declarator name: (identifier) @field)
  (#eq? @ann "Column")
  (#eq? @key "unique")) @uniqued
