package synth

import (
	"strings"

	"github.com/brianvoe/gofakeit/v7"
)

// lang holds the words of a language. English comes from gofakeit; Spanish from the lists below, because gofakeit
// has no Spanish data.
type lang struct{ es bool }

func langFor(code string) lang { return lang{es: strings.HasPrefix(strings.ToLower(code), "es")} }

var (
	esFirst = []string{"Lucía", "Mateo", "Valentina", "Santiago", "Camila", "Sebastián", "Daniela", "Andrés",
		"Sofía", "Diego"}
	esLast = []string{"García", "Rodríguez", "Martínez", "López", "Gómez", "Fernández", "Pérez", "Sánchez",
		"Romero", "Torres"}
	esWords = []string{"casa", "río", "camino", "luz", "mercado", "puente", "jardín", "libro", "montaña",
		"ventana", "plaza", "norte"}
	esCities  = []string{"La Paz", "Santa Cruz", "Cochabamba", "Bogotá", "Lima", "Quito", "Sucre", "Medellín"}
	esCountry = []string{"Bolivia", "Colombia", "Perú", "Ecuador", "Chile", "Argentina", "México"}
	esStreet  = []string{"Calle Bolívar", "Avenida Sucre", "Calle Junín", "Avenida Arce", "Calle Murillo"}
)

func pick(f *gofakeit.Faker, list []string) string { return list[f.IntN(len(list))] }

func (l lang) first(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esFirst)
	}
	return f.FirstName()
}

func (l lang) last(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esLast)
	}
	return f.LastName()
}

func (l lang) word(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esWords)
	}
	return strings.ToLower(f.NounAbstract())
}

func (l lang) city(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esCities)
	}
	return f.City()
}

func (l lang) country(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esCountry)
	}
	return f.Country()
}

func (l lang) street(f *gofakeit.Faker) string {
	if l.es {
		return pick(f, esStreet)
	}
	return f.StreetName()
}

func (l lang) sentence(f *gofakeit.Faker, words int) string {
	parts := make([]string, words)
	for i := range parts {
		parts[i] = l.word(f)
	}
	s := strings.Join(parts, " ")
	return strings.ToUpper(s[:1]) + s[1:]
}

// ascii removes the accents of the Spanish lists so they are valid in emails and user names.
func (lang) ascii(s string) string {
	r := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ñ", "n", "Á", "A", "É", "E", "Í", "I",
		"Ó", "O", "Ú", "U", "Ñ", "N", " ", "")
	return strings.ToLower(r.Replace(s))
}
