; @GetMapping("/path") public ... method(...)
(method_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list (string_literal (string_fragment) @path))))
  name: (identifier) @method
  (#any-of? @ann "GetMapping" "PostMapping" "PutMapping" "PatchMapping" "DeleteMapping"))
