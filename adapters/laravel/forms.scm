; public function store(StoreUserRequest $request): Laravel validates the class before it runs the action
(method_declaration
  parameters: (formal_parameters
    (simple_parameter
      type: (named_type [(name) @form (qualified_name (name) @form)])))
  (#match? @form "Request$")
  (#not-any-of? @form "Request" "FormRequest" "ServerRequest")) @action
