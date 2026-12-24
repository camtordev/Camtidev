package sqldump

import (
	"regexp"
	"slices"
	"strings"
)

// dropped are the statements that do not belong in the database of the sandbox: they create or choose databases, users
// and permissions, change the server, or read its files. Transactions and locks are dropped too, so that a statement
// that fails does not lose the others.
var dropped = map[string]*regexp.Regexp{
	EngineMySQL: regexp.MustCompile(`(?i)^\s*(` +
		`(CREATE|DROP|ALTER)\s+(DATABASE|SCHEMA|USER|ROLE)|GRANT|REVOKE|FLUSH|RESET|SHUTDOWN|KILL|INSTALL|UNINSTALL|` +
		`LOAD\s+(DATA|XML)|CHANGE|SET\s+(GLOBAL|PERSIST|PERSIST_ONLY|PASSWORD|@@GLOBAL|@@PERSIST|` +
		`(@@)?(SESSION\s*\.?\s*)?(autocommit|SQL_LOG_BIN))|` +
		`BEGIN|START\s+TRANSACTION|COMMIT|ROLLBACK|SAVEPOINT|(UN)?LOCK\s+TABLES?)\b`),
	EnginePostgres: regexp.MustCompile(`(?i)^\s*(` +
		`(CREATE|DROP|ALTER)\s+(DATABASE|USER|ROLE|GROUP|TABLESPACE|SUBSCRIPTION|SYSTEM)|GRANT|REVOKE|` +
		`ALTER\s+DEFAULT\s+PRIVILEGES|ALTER\s[^;]*\sOWNER\s+TO|COMMENT\s+ON\s+(EXTENSION|DATABASE|ROLE)|` +
		`SET\s+((SESSION|LOCAL)\s+)?(ROLE|(SESSION\s+)?AUTHORIZATION)|BEGIN|START\s+TRANSACTION|COMMIT|ROLLBACK|END|` +
		`SAVEPOINT|LOCK)\b`),
}

// copyTable matches a COPY; one that does not read the rows of the file reads or writes files of the server.
var copyTable = regexp.MustCompile(`(?i)^\s*COPY\b`)

// Headers of the scripts. The tables of a dump come in any order, and the old dumps have dates such as 0000-00-00 that
// the current mode of MySQL rejects.
const (
	headerMySQL = "SET SESSION foreign_key_checks=0, unique_checks=0, sql_mode='NO_AUTO_VALUE_ON_ZERO', autocommit=0;\n"
	footerMySQL = "COMMIT;\n"
	// Without triggers, the rows of a table can come before the ones they point to.
	headerPostgres = "SET session_replication_role = replica;\nSET synchronous_commit = off;\n"
	// delimiter ends the statements that have a semicolon inside, such as the body of a trigger.
	delimiter = "$bunji$"
)

// Script returns the statements of the file for the client of engine, rewritten so that they work on the database the
// client is connected to and on no other one, whatever name the file gives it.
func (f File) Script(engine string) string {
	var b strings.Builder
	if engine == EngineMySQL {
		b.WriteString(headerMySQL)
	} else {
		b.WriteString(headerPostgres)
	}
	databases := f.databases()
	for _, st := range f.statements {
		if st.client || dropped[engine].MatchString(st.code) {
			continue
		}
		if engine == EngineMySQL {
			writeMySQL(&b, st, databases)
		} else if !copyTable.MatchString(st.code) || copyStdin.MatchString(st.code) {
			writePostgres(&b, st)
		}
	}
	if engine == EngineMySQL {
		b.WriteString(footerMySQL)
	}
	return b.String()
}

func writePostgres(b *strings.Builder, st statement) {
	b.WriteString(strings.TrimSpace(cut(st, backslash.FindAllStringIndex(st.code, -1))) + ";\n")
	if copyStdin.MatchString(st.code) {
		b.WriteString(st.data)
		if st.data != "" && !strings.HasSuffix(st.data, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\\.\n")
	}
}

func writeMySQL(b *strings.Builder, st statement, databases []*regexp.Regexp) {
	spans := append(backslash.FindAllStringIndex(st.code, -1), definer.FindAllStringIndex(st.code, -1)...)
	for _, re := range databases {
		for _, m := range re.FindAllStringSubmatchIndex(st.code, -1) {
			spans = append(spans, m[2:4])
		}
	}
	text := strings.TrimSpace(cut(st, spans))
	if !strings.Contains(st.code, ";") {
		b.WriteString(text + "\n;\n")
		return
	}
	b.WriteString("DELIMITER " + delimiter + "\n" + text + "\n" + delimiter + "\nDELIMITER ;\n")
}

// backslash outside a string is a command of the client, such as \! that runs a program.
var backslash = regexp.MustCompile(`\\`)

// definer is the user that owns a view, a trigger or a routine, which the sandbox does not have.
var definer = regexp.MustCompile("(?i)\\bDEFINER\\s*=\\s*(`[^`]*`|'[^']*'|\"[^\"]*\"|\\w+)" +
	"(\\s*@\\s*(`[^`]*`|'[^']*'|\"[^\"]*\"|[\\w.%-]+))?")

// databaseName and qualifiedTable find the names that the file gives to its databases.
var (
	databaseName = regexp.MustCompile(`(?i)^\s*(?:USE|(?:CREATE|DROP)\s+(?:DATABASE|SCHEMA)` +
		`(?:\s+IF\s+(?:NOT\s+)?EXISTS)?)\s+(` + ident + `)`)
	qualifiedTable = regexp.MustCompile(qualified(`(?:` + ident + `)`))
)

// qualified matches a table with the database q before it, where only a table can be; the group is what goes away.
func qualified(q string) string {
	return `(?i)\b(?:TABLE|INTO|UPDATE|VIEW|REFERENCES|TRIGGER|PROCEDURE|FUNCTION)\s+(?:IF\s+(?:NOT\s+)?EXISTS\s+)?(` +
		q + `\s*\.\s*)(?:` + ident + `)`
}

// databases returns, for the databases that the file names, the expressions that find them before a table or a column.
// When one is also the name of a table, x.y may be a column, so it only counts where a table goes.
func (f File) databases() []*regexp.Regexp {
	var names []string
	add := func(id string) {
		if n := unquote(id); !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	for _, st := range f.statements {
		if m := databaseName.FindStringSubmatch(st.code); m != nil {
			add(m[1])
		}
		for _, m := range qualifiedTable.FindAllStringSubmatch(st.code[:min(len(st.code), 1<<16)], -1) {
			add(strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m[1]), ".")))
		}
	}
	out := make([]*regexp.Regexp, 0, len(names))
	for _, n := range names {
		q := "(?:`" + regexp.QuoteMeta(n) + "`|" + `\b` + regexp.QuoteMeta(n) + ")"
		if f.creates[strings.ToLower(n)] {
			out = append(out, regexp.MustCompile(qualified(q)))
			continue
		}
		out = append(out, regexp.MustCompile("("+q+`\s*\.\s*)`+"[`\\p{L}_]"))
	}
	return out
}

// cut returns the text of st without the spans of its code.
func cut(st statement, spans [][]int) string {
	if len(spans) == 0 {
		return st.text
	}
	slices.SortFunc(spans, func(a, b []int) int { return a[0] - b[0] })
	var b strings.Builder
	at := 0
	for _, s := range spans {
		if s[0] < at {
			continue
		}
		b.WriteString(st.text[at:s[0]])
		at = s[1]
	}
	return b.String() + st.text[at:]
}

// Latin reports whether the file is not in UTF-8, so its bytes are read as Latin-1.
func (f File) Latin() bool { return f.latin }

// Tables returns how many tables the file creates.
func (f File) Tables() int { return len(f.creates) }
