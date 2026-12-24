package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-03.1: a text cut to the length of its column stays valid: half a letter made PostgreSQL refuse the row.
func TestDAT03_1_ShortenKeepsWholeLetters(t *testing.T) {
	assert.Equal(t, "Mar", shorten("María", 4))
	assert.Equal(t, "Marí", shorten("María", 5))
	assert.Equal(t, "Ana", shorten("Ana", 5))
	assert.Empty(t, shorten("ñ", 1))
}
