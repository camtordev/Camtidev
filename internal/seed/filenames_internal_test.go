package seed

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// HU-DAT-03 (E-119): a column with which a template builds the name of a picture takes the names of the files that
// are there, in Rails, Blade, Django and JSX; the other columns are not touched.
func TestDAT03_ValuesThatAreNamesOfFiles(t *testing.T) {
	for name, c := range map[string]struct{ template, file, folder string }{
		"rails": {`<%= image_tag "#{bill.icon}.png" %>`, "app/views/bills/index.html.erb", "app/assets/images"},
		"blade": {`<img src="{{ asset('img/' . $bill->icon . '.png') }}">`, "resources/views/b.blade.php",
			"public/img"},
		"django": {`<img src="{% static 'icons/' %}{{ bill.icon }}.png">`, "bills/templates/b.html",
			"bills/static/icons"},
		"jsx": {"<img src={`/icons/${bill.icon}.png`} />", "src/Bill.jsx", "public/icons"},
	} {
		dir := t.TempDir()
		write := func(rel, text string) {
			require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, rel)), 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(dir, rel), []byte(text), 0o600))
		}
		write(c.file, c.template)
		write(c.folder+"/house.png", "")
		write(c.folder+"/car.png", "")
		write(c.folder+"/logo.svg", "")

		var got []synth.State
		for _, s := range statesOf(dir) {
			if s.Column == "icon" {
				got = append(got, s)
			}
		}
		assert.Equal(t, []synth.State{{Of: "bill", Column: "icon", Value: "car", Declared: true},
			{Of: "bill", Column: "icon", Value: "house", Declared: true}}, got, name)
	}
}
