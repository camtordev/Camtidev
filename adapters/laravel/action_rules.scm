; $request->validate([...]), request()->validate([...]) and $this->validate([...]); later arguments are messages
(member_call_expression
  name: (name) @call
  arguments: (arguments . (argument (array_creation_expression) @rules))
  (#eq? @call "validate"))

; $request->validateWithBag('bag', [...])
(member_call_expression
  name: (name) @call
  arguments: (arguments . (argument) . (argument (array_creation_expression) @rules))
  (#eq? @call "validateWithBag"))

; $this->validate($request, [...])
(member_call_expression
  object: (variable_name) @object
  name: (name) @call
  arguments: (arguments
    . (argument [(variable_name) (function_call_expression) (member_access_expression)])
    . (argument (array_creation_expression) @rules))
  (#eq? @object "$this")
  (#eq? @call "validate"))

; Request::validate([...])
(scoped_call_expression
  scope: (name) @facade
  name: (name) @call
  arguments: (arguments . (argument (array_creation_expression) @rules))
  (#eq? @facade "Request")
  (#eq? @call "validate"))

; Validator::make($data, [...]) and Validator::validate($data, [...])
(scoped_call_expression
  scope: (name) @facade
  name: (name) @call
  arguments: (arguments . (argument) . (argument (array_creation_expression) @rules))
  (#eq? @facade "Validator")
  (#any-of? @call "make" "validate"))
