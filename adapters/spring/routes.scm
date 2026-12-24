; @GetMapping("/path") public ... method(...)
(method_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list (string_literal (string_fragment) @path))))
  name: (identifier) @method
  (#any-of? @ann "GetMapping" "PostMapping" "PutMapping" "PatchMapping" "DeleteMapping"))

; @GetMapping(value = "/path", produces = "...") and @GetMapping(path = "/path")
(method_declaration
  (modifiers
    (annotation
      name: (identifier) @ann
      arguments: (annotation_argument_list
        (element_value_pair key: (identifier) @key value: (string_literal (string_fragment) @path)))))
  name: (identifier) @method
  (#any-of? @key "value" "path")
  (#any-of? @ann "GetMapping" "PostMapping" "PutMapping" "PatchMapping" "DeleteMapping"))

; @PostMapping: the path of the class
(method_declaration
  (modifiers (marker_annotation name: (identifier) @bare))
  name: (identifier) @method
  (#any-of? @bare "GetMapping" "PostMapping" "PutMapping" "PatchMapping" "DeleteMapping")) @root
