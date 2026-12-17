package agent

import (
	"strings"
	"unicode"
)

// Words that tell Spanish from English in a short question (HU-AGE-06).
var (
	spanishWords = wordSet("cómo como qué que dónde donde cuál cual por para puedo hago hacer es el la los las " +
		"un una de del en mi mis con se sirve este esta esto ese esa pantalla campo botón")
	englishWords = wordSet("how what where which why can do does is are the a an of to in on my with this " +
		"that it i for screen field button create edit")
)

func wordSet(s string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(s) {
		set[w] = true
	}
	return set
}

// DetectLang returns "es" or "en" for the language of text, or fallback when it cannot tell
// (CA-AGE-06.1). The fixed messages of the agent follow it; the LLM is told to answer in the
// language of the question.
func DetectLang(text, fallback string) string {
	es, en := 0, 0
	if strings.ContainsAny(text, "¿¡ñÑ") {
		es += 2
	}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r)
	}) {
		if spanishWords[w] {
			es++
		}
		if englishWords[w] {
			en++
		}
		if strings.ContainsAny(w, "áéíóú") {
			es++
		}
	}
	switch {
	case es > en:
		return "es"
	case en > es:
		return "en"
	}
	return fallback
}

// forQuestion returns a copy of the agent for q: fixed messages in the language of the question and,
// when the replica tells the role of the session (HU-REP-04), that role. The copy shares the graph
// and the conversation memory.
func (a *Guide) forQuestion(q Question) *Guide {
	c := *a
	c.cfg.Lang = DetectLang(q.Text, a.cfg.Lang)
	if q.Role != "" && q.Role != a.cfg.Role {
		if r, err := a.graph.role(q.Role); err == nil {
			c.cfg.Role, c.roleID = r.Name, r.ID
		}
	}
	return &c
}
