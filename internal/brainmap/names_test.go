package brainmap

import (
	"slices"
	"testing"

	"github.com/camtordev/bunji/internal/codemap"
	"github.com/camtordev/bunji/internal/live"
)

// The same field is one, also when the screen gives it an identifier that changes in every visit.
func TestSameFields(t *testing.T) {
	page := &live.Page{Fields: []live.Field{
		{Name: "email", Named: true, Label: "Mail"},
		{Name: "text-input-665c2905-b0ce-433f-adb2-c02421aaf633", Label: "First name:"},
		{Name: "postalCode", Label: "ZIP"},
		{Name: ":r3:", Label: "Phone"},
		{Name: "note1", Label: "Note"}, {Name: "note2", Label: "Note"},
		{Name: "city", Named: true, Label: "Town"},
		{Name: "select-86fad20c-7a8f-4310-bb61-d86afbd25190", Label: "Favourite colour *"},
	}, Elements: []live.Element{{Name: "Save", Fills: []string{"email", ":r3:"}}}}
	r := &codemap.Route{Fields: []codemap.Field{{Name: "email", Label: "Email"},
		{Name: "first_name", Label: "First name"},
		{Name: "postal_code"}, {Name: "phone"}, {Name: "note", Label: "Note"}, {Name: "town_id", Label: "Town"}}}
	got := sameFields(page, r)
	var names []string
	for _, f := range got.Fields {
		names = append(names, f.Name)
	}
	want := []string{"email", "first_name", "postal_code", "phone", "note1", "note2", "city", "favouritecolour"}
	if !slices.Equal(names, want) {
		t.Errorf("names = %v\nwant    %v", names, want)
	}
	if !slices.Equal(got.Elements[0].Fills, []string{"email", "phone"}) {
		t.Errorf("fills = %v", got.Elements[0].Fills)
	}
	if page.Fields[3].Name != ":r3:" {
		t.Error("what was seen was changed")
	}
}
