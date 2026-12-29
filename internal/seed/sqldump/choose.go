package sqldump

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

// choose returns the files to load, in order: the best file that creates tables, the files that create other tables,
// the steps that change those, and the files that only fill them. A file that creates a table again is another
// version of the same database and stays out, so one full dump wins over its parts.
func choose(files []File, readme string) []File {
	var creators, changes, fillers []File
	for _, f := range files {
		switch {
		case len(f.alters) > 0 && len(f.creates)+len(f.drops) == 0 && numbered.MatchString(path.Base(f.Path)):
			changes = append(changes, f)
		case named(path.Base(f.Path), changeWords):
			continue
		case len(f.creates) > 0:
			creators = append(creators, f)
		case f.fills():
			fillers = append(fillers, f)
		}
	}
	if len(creators) == 0 {
		return nil
	}
	rankCreators(creators, fillers, readme)
	made, filled := map[string]bool{}, map[string]bool{}
	var schema, data []File
	for _, f := range creators {
		if !overlaps(f.creates, made) {
			schema = append(schema, f)
			maps.Copy(made, f.creates)
			maps.Copy(filled, f.inserts)
		}
	}
	data = stepsOf(schema, changes, made)
	rank(fillers, func(f File) int { return len(f.inserts) + mentioned(readme, f) })
	bySet(fillers)
	for _, f := range fillers {
		if within(f.inserts, made) && !overlaps(f.inserts, filled) {
			data = append(data, f)
			maps.Copy(filled, f.inserts)
		}
	}
	return append(inOrder(schema), inOrder(data)...)
}

// stepsOf returns the changes that are steps of the same sequence as the files that create the tables. Without the one
// that adds is_admin to the users, everybody was an administrator in wde-online-shop.
func stepsOf(schema, changes []File, made map[string]bool) []File {
	var steps []File
	for _, f := range changes {
		sequence := slices.ContainsFunc(schema, func(s File) bool {
			return path.Dir(s.Path) == path.Dir(f.Path) && numbered.MatchString(path.Base(s.Path))
		})
		if sequence && within(f.alters, made) {
			steps = append(steps, f)
		}
	}
	return steps
}

// rankCreators sorts the files that create tables, the best first: the one with more tables, counting twice those that
// get rows from it or from the files next to it. The one that the README names wins if it is not a small part.
func rankCreators(creators, fillers []File, readme string) {
	score := map[string]int{}
	most := 0
	for _, f := range creators {
		rows := maps.Clone(f.inserts)
		for _, d := range fillers {
			if path.Dir(d.Path) == path.Dir(f.Path) {
				maps.Copy(rows, d.inserts)
			}
		}
		score[f.Path] = len(f.creates)
		for t := range f.creates {
			if rows[t] {
				score[f.Path]++
			}
		}
		most = max(most, score[f.Path])
	}
	rank(creators, func(f File) int {
		if n := score[f.Path]; 2*n < most {
			return n
		}
		return score[f.Path] + most*mentioned(readme, f)
	})
}

// bySet puts first the files of the folder that fills more tables together: one file for each table is a set, and a
// loose file that fills some of them again would leave out the others (air-ticket-system).
func bySet(fillers []File) {
	sets := map[string]map[string]bool{}
	for _, f := range fillers {
		dir := path.Dir(f.Path)
		if sets[dir] == nil {
			sets[dir] = map[string]bool{}
		}
		maps.Copy(sets[dir], f.inserts)
	}
	slices.SortStableFunc(fillers, func(a, b File) int {
		return cmp.Compare(len(sets[path.Dir(b.Path)]), len(sets[path.Dir(a.Path)]))
	})
}

// rank sorts files by score, the best first; then the ones that are not of a test, the least deep and the first by
// name.
func rank(files []File, score func(File) int) {
	slices.SortStableFunc(files, func(a, b File) int {
		return cmp.Or(cmp.Compare(forTests(a), forTests(b)), cmp.Compare(score(b), score(a)),
			cmp.Compare(strings.Count(a.Path, "/"), strings.Count(b.Path, "/")), strings.Compare(a.Path, b.Path))
	})
}

// forTests returns 1 for a file named as one of the tests, when there may be another one.
func forTests(f File) int {
	if slices.Contains(words(path.Base(f.Path)), "test") {
		return 1
	}
	return 0
}

// mentioned returns 1 when the README names the file.
func mentioned(readme string, f File) int {
	if strings.Contains(readme, path.Base(f.Path)) {
		return 1
	}
	return 0
}

// inOrder sorts files by name, the numbers by their value, and puts each one after those that create the tables it
// points to.
func inOrder(files []File) []File {
	slices.SortStableFunc(files, func(a, b File) int { return strings.Compare(natural(a.Path), natural(b.Path)) })
	out := make([]File, 0, len(files))
	for len(files) > 0 {
		next := slices.IndexFunc(files, func(f File) bool {
			return !slices.ContainsFunc(files, func(o File) bool {
				return o.Path != f.Path && overlaps(o.creates, f.refs)
			})
		})
		next = max(next, 0) // two files that point to each other keep the order of their names
		out = append(out, files[next])
		files = slices.Delete(files, next, next+1)
	}
	return out
}

var digits = regexp.MustCompile(`\d+`)

// natural returns a key in which 2 comes before 10.
func natural(p string) string {
	return digits.ReplaceAllStringFunc(strings.ToLower(p), func(n string) string {
		return strings.Repeat("0", max(0, 20-len(n))) + n
	})
}

func overlaps(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func within(a, b map[string]bool) bool {
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}
