package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-03.1: a small number whose name only has the word of a flag stays a number, and the opposite of a flag that
// shows something hides it.
func TestDAT03_1_WordsOfAFlagInOtherNames(t *testing.T) {
	for _, name := range []string{"available_seats", "blocked_days", "visible_items", "hidden_rows"} {
		gen, _ := kindOf(Column{Name: name, Type: "tinyint"})
		assert.Equal(t, "int", gen, name)
	}
	g := newGen(1, "es")
	for _, name := range []string{"unpublished", "is_unavailable", "not_available", "no_disponible"} {
		for range 50 {
			assert.Equal(t, false, flag(g, Column{Name: name, Type: "boolean"}), name)
		}
	}
}
