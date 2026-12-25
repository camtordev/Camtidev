package synth

import (
	"errors"
	"fmt"
	"sort"
)

// ErrCycle is returned when the foreign keys form a cycle that no nullable column can break.
var ErrCycle = errors.New("synth: foreign keys form a cycle of required columns")

// Deferred is a foreign key left NULL on insert and filled with an UPDATE at the end, to break a cycle.
type Deferred struct {
	Table string
	FK
}

// Order returns the tables from parents to children. A foreign key of a cycle is deferred when its column accepts
// NULL; a table that refers to itself is not a cycle (its rows refer to rows generated before them).
func Order(s Schema) ([]string, []Deferred, error) {
	deferred := map[string]bool{} // "table.column"
	var out []Deferred
	for {
		order, cyc := kahn(s, deferred)
		if cyc == nil {
			return order, out, nil
		}
		fk, ok := breakable(s, cyc, deferred)
		if !ok {
			return nil, nil, fmt.Errorf("%w: %v", ErrCycle, cyc)
		}
		deferred[fk.Table+"."+fk.Column] = true
		out = append(out, fk)
	}
}

// kahn sorts the tables; when it cannot, it returns the tables left in the cycle.
func kahn(s Schema, deferred map[string]bool) ([]string, map[string]bool) {
	indeg, children := dependencies(s, deferred)
	var ready, order []string
	for name, n := range indeg {
		if n == 0 {
			ready = append(ready, name)
		}
	}
	for len(ready) > 0 {
		sort.Strings(ready)
		name := ready[0]
		ready = ready[1:]
		order = append(order, name)
		for _, c := range children[name] {
			if indeg[c]--; indeg[c] == 0 {
				ready = append(ready, c)
			}
		}
	}
	if len(order) == len(indeg) {
		return order, nil
	}
	left := map[string]bool{}
	for name, n := range indeg {
		if n > 0 {
			left[name] = true
		}
	}
	return order, left
}

// dependencies counts, for each table, the parents it waits for, and lists the children of each table.
func dependencies(s Schema, deferred map[string]bool) (map[string]int, map[string][]string) {
	indeg := map[string]int{}
	children := map[string][]string{}
	for _, t := range s.Tables {
		indeg[t.Name] += 0
		for _, fk := range t.FKs {
			if _, known := s.Table(fk.RefTable); !known || fk.RefTable == t.Name || deferred[t.Name+"."+fk.Column] {
				continue
			}
			indeg[t.Name]++
			children[fk.RefTable] = append(children[fk.RefTable], t.Name)
		}
	}
	return indeg, children
}

// breakable returns a foreign key that can wait and is really in a cycle. The tables that only depend on one are left
// too, and to put off their keys breaks nothing: the same one was chosen for ever, until the memory ended (FitPlan).
func breakable(s Schema, left, deferred map[string]bool) (Deferred, bool) {
	for _, t := range s.Tables {
		if !left[t.Name] {
			continue
		}
		for _, fk := range t.FKs {
			c, _ := t.Column(fk.Column)
			if c != nil && c.Nullable && left[fk.RefTable] && fk.RefTable != t.Name &&
				!deferred[t.Name+"."+fk.Column] && reaches(s, fk.RefTable, t.Name, deferred, map[string]bool{}) {
				return Deferred{Table: t.Name, FK: fk}, true
			}
		}
	}
	return Deferred{}, false
}

// reaches reports whether the foreign keys lead from a table to another one.
func reaches(s Schema, from, to string, deferred, seen map[string]bool) bool {
	if from == to {
		return true
	}
	t, ok := s.Table(from)
	if !ok || seen[from] {
		return false
	}
	seen[from] = true
	for _, fk := range t.FKs {
		if !deferred[from+"."+fk.Column] && reaches(s, fk.RefTable, to, deferred, seen) {
			return true
		}
	}
	return false
}
