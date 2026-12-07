; Route::get('/uri', [Controller::class, 'action'])
(scoped_call_expression
  scope: (name) @facade
  name: (name) @method
  arguments: (arguments
    (argument (string (string_content) @uri))
    (argument
      (array_creation_expression
        (array_element_initializer (class_constant_access_expression . (name) @class))
        (array_element_initializer (string (string_content) @action)))))
  (#eq? @facade "Route")
  (#any-of? @method "get" "post" "put" "patch" "delete" "options" "any")) @route

; Route::get('/uri', Controller::class) — an invokable controller
(scoped_call_expression
  scope: (name) @facade
  name: (name) @method
  arguments: (arguments
    (argument (string (string_content) @uri))
    (argument (class_constant_access_expression . (name) @invokable)))
  (#eq? @facade "Route")
  (#any-of? @method "get" "post" "put" "patch" "delete" "options" "any")) @route

; Route::get(...)->middleware('role:admin')
(member_call_expression
  object: (scoped_call_expression
    scope: (name) @facade
    name: (name) @method
    arguments: (arguments (argument (string (string_content) @uri))))
  name: (name) @chained
  arguments: (arguments (argument (string (string_content) @middleware)))
  (#eq? @facade "Route")
  (#any-of? @method "get" "post" "put" "patch" "delete" "options" "any")
  (#eq? @chained "middleware")) @route
