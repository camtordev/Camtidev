; 'field' => ['required', 'max:255'] and 'field' => 'required|max:255'
(array_element_initializer
  (string (string_content) @field)
  (array_creation_expression
    (array_element_initializer (string (string_content) @rule)))) @pair

(array_element_initializer
  (string (string_content) @field)
  (string (string_content) @rule)) @pair

; 'field' => [Rule::unique('table', 'column')]
(array_element_initializer
  (string (string_content) @field)
  (array_creation_expression
    (array_element_initializer
      [
        (scoped_call_expression
          scope: (name) @ruleclass
          name: (name) @rulekind
          arguments: (arguments
            . (argument (string (string_content) @table))
            . (argument (string (string_content) @column))))
        (member_call_expression
          object: (scoped_call_expression
            scope: (name) @ruleclass
            name: (name) @rulekind
            arguments: (arguments
            . (argument (string (string_content) @table))
            . (argument (string (string_content) @column)))))
      ]))
  (#eq? @ruleclass "Rule")
  (#eq? @rulekind "unique")) @pair
