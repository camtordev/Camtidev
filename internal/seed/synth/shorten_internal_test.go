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

// CA-DAT-03.1: a number fits the digits of its column, also after the database rounds it.
func TestDAT03_1_NumbersUnderTheirBound(t *testing.T) {
	g := newGen(3, "en")
	for range 300 {
		v, ok := g.value("amount", Column{Name: "crawl_delay", Type: "numeric", Under: 100}).(float64)
		assert.True(t, ok)
		assert.Less(t, v, 99.95)
	}
	assert.Equal(t, 5000.5, under(5000.5, 0))
}
