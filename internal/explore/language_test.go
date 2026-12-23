package explore

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-EXP-03.2: the language of an observed message is a code the model accepts. A page without lang (the Django
// app of django-beginners-guide) took "und", which the model rejected, and the run stopped at the model stage.
func TestEXP03_2_MessageLanguageIsAlwaysACode(t *testing.T) {
	assert.Equal(t, "es", language("en", Page{Lang: "es-CO"}), "the page says it")
	assert.Equal(t, "fr", language("en", Page{}, Page{Lang: "FR"}), "the page before says it")
	assert.Equal(t, "es", language("es", Page{}), "no page says it: the project")
	assert.Equal(t, "pt", language("pt-BR", Page{Lang: "english"}), "an invalid attribute is not a code")
	assert.Equal(t, "en", language("", Page{Lang: "und"}), "nothing says it: English")
}
