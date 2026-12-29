package sqldump

import (
	"regexp"
	"strings"
)

// File is an SQL file of the project and what it does.
type File struct {
	// Path is relative to the project, with slashes.
	Path string
	// creates, alters, inserts, drops and refs are the tables that it creates, changes, fills, removes and points to.
	creates, alters, inserts, drops, refs map[string]bool
	dialect                               string
	statements                            []statement
	latin                                 bool
	// reads and writes count the statements that ask for rows and that add them.
	reads, writes int
}

// fills reports whether the file only adds rows. One with more questions than rows is a collection of the queries of
// the application, whose values are gaps to fill, and not the data of its database.
func (f File) fills() bool { return len(f.inserts) > 0 && len(f.drops) == 0 && f.reads <= f.writes }

// name matches an identifier with the database or schema before it, if any; the last group is the table.
const name = `(?:(?:` + ident + `)\s*\.\s*)*(` + ident + `)`

// ident is an identifier, quoted as in MySQL, in the standard, or in SQL Server.
const ident = "`[^`]+`" + `|"[^"]+"|\[[^\]]+\]|[\p{L}_][\p{L}\p{N}_$]*`

var (
	createTable = regexp.MustCompile(`(?i)^\s*CREATE\s+(?:UNLOGGED\s+)?TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?` + name)
	alterTable  = regexp.MustCompile(`(?i)^\s*ALTER\s+TABLE\s+(?:IF\s+EXISTS\s+)?(?:ONLY\s+)?` + name)
	insertInto  = regexp.MustCompile(`(?i)^\s*(?:(?:INSERT|REPLACE)\s+(?:\w+\s+)*?INTO|COPY)\s+` + name)
	dropTable   = regexp.MustCompile(`(?i)^\s*DROP\s+TABLE\s+(?:IF\s+EXISTS\s+)?` + name)
	references  = regexp.MustCompile(`(?i)\bREFERENCES\s+` + name)
	// query matches a statement that shows rows; a dump of PostgreSQL has others, which change its settings.
	query = regexp.MustCompile(`(?is)^\s*SELECT\b.*\bFROM\b`)
)

// parse reads a file in the dialect of engine.
func parse(path, src, engine string) File {
	f := File{Path: path, creates: map[string]bool{}, inserts: map[string]bool{}, drops: map[string]bool{},
		alters: map[string]bool{}, refs: map[string]bool{}, statements: scan(src, engine)}
	marks := map[string]int{}
	for _, st := range f.statements {
		// The rows of an INSERT say nothing that its start does not, and can be megabytes.
		code := st.code[:min(len(st.code), 1<<16)]
		collect(f.inserts, insertInto, code)
		collect(f.creates, createTable, code)
		collect(f.alters, alterTable, code)
		collect(f.drops, dropTable, code)
		collect(f.refs, references, code)
		if insertInto.MatchString(code) {
			f.writes++
		} else if query.MatchString(code) {
			f.reads++
		}
		countMarks(marks, st, code)
	}
	f.dialect = dialectOf(marks, engine)
	return f
}

// collect adds the tables that re finds in code.
func collect(to map[string]bool, re *regexp.Regexp, code string) {
	for _, m := range re.FindAllStringSubmatch(code, -1) {
		to[strings.ToLower(unquote(m[1]))] = true
	}
}

// unquote removes the quotes of an identifier.
func unquote(id string) string {
	if len(id) > 1 && strings.ContainsRune("`\"[", rune(id[0])) {
		return id[1 : len(id)-1]
	}
	return id
}

// dialectMarks are what only one engine writes; other stands for the engines that the sandbox does not have.
var dialectMarks = map[string][]*regexp.Regexp{
	EngineMySQL: {regexp.MustCompile("`"), regexp.MustCompile(`(?i)\bENGINE\s*=`),
		regexp.MustCompile(`(?i)\bAUTO_INCREMENT\b`), regexp.MustCompile(`(?i)\bUNSIGNED\b`),
		regexp.MustCompile(`(?i)\b(TINYINT|MEDIUMTEXT|LONGTEXT|DATETIME)\b`),
		regexp.MustCompile(`(?i)\bON\s+UPDATE\s+CURRENT_TIMESTAMP\b`), regexp.MustCompile(`(?i)\bCOMMENT\s*=?\s*'`)},
	EnginePostgres: {regexp.MustCompile(`(?i)\b(SMALL|BIG)?SERIAL\b`), regexp.MustCompile(`(?i)\bnextval\s*\(`),
		regexp.MustCompile(`::\s*\w`), regexp.MustCompile(`(?i)\bplpgsql\b`),
		regexp.MustCompile(`(?i)\bFROM\s+STDIN\b`),
		regexp.MustCompile(`(?i)\b(OWNER\s+TO|CREATE\s+EXTENSION|pg_catalog)\b`),
		regexp.MustCompile(`(?i)\b(TIMESTAMPTZ|JSONB|BYTEA|WITH(OUT)?\s+TIME\s+ZONE|CHARACTER\s+VARYING)\b`),
		regexp.MustCompile(`(?i)\bAS\s+(IDENTITY|ENUM)\b`)},
	otherEngine: {regexp.MustCompile(`(?i)\[dbo\]|\bdbo\.`), regexp.MustCompile(`(?i)\bIDENTITY\s*\(\s*\d`),
		regexp.MustCompile(`(?i)\b(NVARCHAR|VARCHAR2|NVARCHAR2)\b`), regexp.MustCompile(`(?i)\bNUMBER\s*\(`),
		regexp.MustCompile(`(?i)\bAUTOINCREMENT\b`), regexp.MustCompile(`(?i)^\s*PRAGMA\b|\bsqlite_sequence\b`),
		regexp.MustCompile(`(?im)^\s*GO\s*$`)},
}

// countMarks counts, per engine, the kinds of marks of a statement. One backquote in a file is as good as a thousand.
func countMarks(marks map[string]int, st statement, code string) {
	if st.client {
		return
	}
	for engine, list := range dialectMarks {
		for i, re := range list {
			if bit := 1 << i; marks[engine]&bit == 0 && re.MatchString(code) {
				marks[engine] |= bit
			}
		}
	}
}

// dialectOf returns the engine with more kinds of marks, engine in a tie, or "" when the file is plain SQL.
func dialectOf(marks map[string]int, engine string) string {
	count := func(e string) int {
		n := 0
		for m := marks[e]; m > 0; m &= m - 1 {
			n++
		}
		return n
	}
	best, most := "", 0
	for _, e := range []string{engine, EngineMySQL, EnginePostgres, otherEngine} {
		if n := count(e); n > most {
			best, most = e, n
		}
	}
	return best
}
