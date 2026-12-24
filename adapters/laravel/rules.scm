; 'field' => ['required', 'max:255']; of 'unique:users,email,' . $id the text before the first dot is read
(array_element_initializer
  . [(string (string_content) @field) (encapsed_string . (string_content) @field .)]
  (array_creation_expression
    (array_element_initializer
      . [
        (string (string_content) @rule)
        (encapsed_string . (string_content) @rule .)
        (binary_expression left: (string (string_content) @rule))
        (binary_expression left: (binary_expression left: (string (string_content) @rule)))
      ] .))) @pair

; 'field' => 'required|max:255'
(array_element_initializer
  . [(string (string_content) @field) (encapsed_string . (string_content) @field .)]
  . [
    (string (string_content) @rule)
    (encapsed_string . (string_content) @rule .)
    (binary_expression left: (string (string_content) @rule))
    (binary_expression left: (binary_expression left: (string (string_content) @rule)))
  ] @joined .) @pair

; 'field' => [Rule::unique('table', 'column')->ignore($id)], with up to three chained calls
(array_element_initializer
  . [(string (string_content) @field) (encapsed_string . (string_content) @field .)]
  (array_creation_expression
    (array_element_initializer
      . [
        (scoped_call_expression
          scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs)
        (member_call_expression object: (scoped_call_expression
          scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs))
        (member_call_expression object: (member_call_expression object: (scoped_call_expression
          scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs)))
        (member_call_expression object: (member_call_expression object: (member_call_expression object: (scoped_call_expression
          scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs))))
      ] .))
  (#eq? @ruleclass "Rule")) @pair

; 'field' => Rule::in(['a', 'b'])
(array_element_initializer
  . [(string (string_content) @field) (encapsed_string . (string_content) @field .)]
  . [
    (scoped_call_expression
      scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs)
    (member_call_expression object: (scoped_call_expression
      scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs))
    (member_call_expression object: (member_call_expression object: (scoped_call_expression
      scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs)))
    (member_call_expression object: (member_call_expression object: (member_call_expression object: (scoped_call_expression
      scope: (name) @ruleclass name: (name) @rulekind arguments: (arguments) @ruleargs))))
  ] .
  (#eq? @ruleclass "Rule")) @pair
