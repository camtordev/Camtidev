; <input name="email" type="email" required maxLength={50} /> — one match per attribute of each form control
(jsx_self_closing_element
  name: (identifier) @tag
  attribute: (jsx_attribute
    (property_identifier) @attr_name
    [
      (string (string_fragment) @attr_value)
      (jsx_expression (number) @attr_value)
    ]?)
  (#any-of? @tag "input" "select" "textarea")) @element

(jsx_opening_element
  name: (identifier) @tag
  attribute: (jsx_attribute
    (property_identifier) @attr_name
    [
      (string (string_fragment) @attr_value)
      (jsx_expression (number) @attr_value)
    ]?)
  (#any-of? @tag "input" "select" "textarea")) @element
