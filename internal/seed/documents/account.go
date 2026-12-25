package documents

import (
	"fmt"
	"maps"

	"github.com/camtordev/bunji/internal/seed/synth"
)

// kinds are the types of synth for the kinds of a schema of Mongoose that an account may have.
var kinds = map[string]string{"string": "text", "bool": "boolean"}

// accounts makes the first documents of a model of users the ones of the test users, and notes the ones it made.
func (g *generator) accounts(m *model, docs []map[string]any) {
	if m.Abstract {
		return
	}
	columns := make([]synth.Column, 0, len(m.Fields))
	for _, f := range m.Fields {
		c := synth.Column{Name: f.Name, Type: kinds[f.Kind]}
		for _, v := range f.Enum {
			c.Enum = append(c.Enum, fmt.Sprint(v))
		}
		columns = append(columns, c)
	}
	at := 0
	for _, u := range g.cfg.Users {
		values := synth.Account(columns, u)
		if values == nil || at == len(docs) || g.made[u.Login] {
			continue
		}
		maps.Copy(docs[at], values)
		g.made[u.Login] = true
		at++
	}
}
