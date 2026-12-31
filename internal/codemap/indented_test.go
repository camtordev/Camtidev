package codemap

import (
	"strings"
	"testing"
)

// A template of Slim or Haml gives the same form as its ERB, and each thing keeps its line.
func TestIndentedTemplates(t *testing.T) {
	slim := `/ a comment
  that goes on
h1 class="title" = t(".new")
= form_with(model: [:admin, category], class: "contents") do |form|
  .my-5
    = form.label :name, "Name"
    = form.text_field :name, required: true,
      class: "form-input"
    input type="text" name="extra" value=params[:q]
javascript:
  alert("text_field :no")
a href=root_path Home
`
	haml := `-# a comment
%h1.title= t(".new")
= form_with(model: [:admin, category]) do |form|
  .my-5
    = form.label :name, "Name"
    = form.text_field :name, required: true,
      class: "form-input"
    %input{type: "text", :name => "extra"}
:javascript
  alert("text_field :no")
`
	for ext, text := range map[string]string{".slim": slim, ".haml": haml} {
		erb := asERB(text, ext)
		if a, b := strings.Count(erb, "\n"), strings.Count(text, "\n"); a != b {
			t.Errorf("%s: %d lines, want %d\n%s", ext, a, b, erb)
		}
		for _, want := range []string{`<%= t(".new") %></h1>`, `name="extra"`, `class: "form-input" %>`} {
			if !strings.Contains(erb, want) {
				t.Errorf("%s: no %s in\n%s", ext, want, erb)
			}
		}
		if strings.Contains(erb, "alert") || strings.Contains(erb, "goes on") {
			t.Errorf("%s: a script or a comment is in\n%s", ext, erb)
		}
		forms := (&tree{}).ownForms(&file{path: "new" + ext, ext: ".erb", text: erb})
		if len(forms) != 1 || len(forms[0].Fields) == 0 || forms[0].Fields[0].Label != "Name" {
			t.Errorf("%s: forms = %+v", ext, forms)
		}
	}
}
