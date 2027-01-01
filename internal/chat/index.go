package chat

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/camtordev/bunji/internal/bto"
)

// topic is something that people ask about: a screen, a task or an action, with the words of all that it has.
type topic struct {
	id    string
	words map[string]float64
	size  float64
}

// index finds the topics of a question by its words.
type index struct {
	ids    map[string]*bto.Record
	topics []topic
	// in are how many topics have each word, and mean the usual size of one.
	in   map[string]float64
	mean float64
	// of are the records of each screen, and rules the ones of each field.
	of    map[string][]*bto.Record
	rules map[string][]*bto.Record
	sent  map[string][]*bto.Record // sent are the actions of each screen.
}

// The weight of a word by the place where it is: a title says more than the name of a field.
const (
	inTitle  = 4.0
	inFields = 1.5
	inRest   = 1.0
)

func newIndex(b *bto.Brain) *index {
	x := &index{ids: b.ByID(), in: map[string]float64{}, of: map[string][]*bto.Record{},
		rules: map[string][]*bto.Record{}, sent: map[string][]*bto.Record{}}
	for i := range b.Records {
		r := &b.Records[i]
		switch r.Kind {
		case "field", "element", "state":
			x.of[r.Screen] = append(x.of[r.Screen], r)
		case "rule":
			x.rules[r.Field] = append(x.rules[r.Field], r)
		case "action":
			for _, s := range r.ShownIn {
				x.sent[s] = append(x.sent[s], r)
			}
		}
	}
	for i := range b.Records {
		if r := &b.Records[i]; r.Kind == "screen" || r.Kind == "task" || r.Kind == "action" {
			x.add(r)
		}
	}
	for _, t := range x.topics {
		x.mean += t.size / float64(len(x.topics))
		for w := range t.words {
			x.in[w]++
		}
	}
	return x
}

func (x *index) add(r *bto.Record) {
	t := topic{id: r.ID, words: map[string]float64{}}
	put := func(weight float64, texts ...string) {
		for _, s := range texts {
			for _, w := range words(s) {
				t.words[w] += weight
				t.size += weight
			}
		}
	}
	put(inTitle, r.Title, r.Route, purpose(r))
	screen := r.ID
	if r.Kind == "task" {
		screen = x.target(r)
		if s := x.ids[screen]; s != nil {
			put(inTitle, s.Title, s.Route)
		}
	}
	put(inRest, r.Uses...)
	put(inRest, r.Shows...)
	put(inRest, r.Refuses...)
	for _, y := range x.of[screen] {
		if y.Kind == "field" {
			put(inFields, y.Label, y.Name)
			for _, z := range x.rules[y.ID] {
				put(inRest, z.Message)
			}
		} else if y.Name != "(each record)" {
			put(inRest, y.Name, y.Title)
		}
	}
	x.topics = append(x.topics, t)
}

// target is the screen where a task ends.
func (x *index) target(t *bto.Record) string {
	if n := len(t.Steps); n > 0 {
		if e := x.ids[t.Steps[n-1].On]; e != nil {
			return e.Screen
		}
	}
	return ""
}

type found struct {
	id    string
	score float64
	has   int // has is how many words of the question the topic has.
}

// find returns the topics that share words with a text, the closest first (BM25).
func (x *index) find(text string) []found {
	const k, b = 1.4, 0.6
	var asked []map[string]bool // asked are the forms that the system uses of each word of the question
	var rare []float64
	for _, w := range words(text) {
		forms, in := map[string]bool{}, 0.0
		for v, n := range x.in {
			if sameRoot(w, v) {
				forms[v] = true
				in = max(in, n)
			}
		}
		asked = append(asked, forms)
		rare = append(rare, math.Log(1+(float64(len(x.topics))-in+0.5)/(in+0.5)))
	}
	var out []found
	for _, t := range x.topics {
		score, has := 0.0, 0
		for i, forms := range asked {
			n := 0.0
			for v := range forms {
				n = max(n, t.words[v])
			}
			if n == 0 {
				continue
			}
			has++
			score += rare[i] * n * (k + 1) / (n + k*(1-b+b*t.size/x.mean))
		}
		if score > 0 {
			out = append(out, found{t.id, score, has})
		}
	}
	slices.SortFunc(out, func(a, b found) int {
		return cmp.Or(cmp.Compare(b.score, a.score), strings.Compare(a.id, b.id))
	})
	return out
}

// emptyWords say nothing of what a question is about.
const emptyWords = "como para que los las una uno del por con quien quienes puede pueden puedo donde hay son " +
	"esta este esto sistema cual cuales cuanto cuantos cuando pasa sucede tiene hacer hago quiero necesito debo debe " +
	"tener formato regla reglas campo campos dato datos ver mi mis me se si no es el la en un de al lo su sus y o a " +
	"the how can what who where when does do is are to of in on my your for and or with this that it be must have " +
	"format rule rules field fields"

func says(w string) bool { return len(w) > 1 && !strings.Contains(" "+emptyWords+" ", " "+w+" ") }

// sameRoot reports whether two words are forms of the same one, as creo and crear or cliente and clientes: they begin
// with the same letters, all but the end.
func sameRoot(a, b string) bool {
	if a == b {
		return true
	}
	least := min(len(a), len(b))
	need, same := max(3, (3*least+3)/4), 0
	for same < least && a[same] == b[same] {
		same++
	}
	return same >= need
}

// words are the words of a text without accents.
func words(s string) []string {
	var out []string
	other := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	for _, w := range strings.FieldsFunc(split(s), other) {
		if w = strings.ToLower(w); !says(w) {
			continue
		}
		out = append(out, w)
	}
	return out
}

var withoutAccent = strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n", "Á", "A",
	"É", "E", "Í", "I", "Ó", "O", "Ú", "U", "Ñ", "N", "ç", "c", "ã", "a", "õ", "o", "ê", "e", "â", "a", "ô", "o")

// split puts a space between the words of a name such as firstName, and takes the accents away.
func split(s string) string {
	var out strings.Builder
	before := ' '
	for _, r := range withoutAccent.Replace(s) {
		if unicode.IsUpper(r) && unicode.IsLower(before) {
			out.WriteByte(' ')
		}
		out.WriteRune(r)
		before = r
	}
	return out.String()
}

func purpose(r *bto.Record) string {
	if r.Purpose == nil {
		return ""
	}
	return r.Purpose.Text
}
