package synth

import (
	"strings"
)

// sqliteUserTables keeps the tables of the application: no internal sqlite_* tables, no views, no virtual tables.
const sqliteUserTables = "m.type='table' AND substr(m.name,1,7)<>'sqlite_' " +
	"AND coalesce(m.sql,'') NOT LIKE 'CREATE VIRTUAL%'"

// sqliteQueries read sqlite_master and the PRAGMA table functions (SQLite 3.16 or later). They return the same
// columns as the queries of the other engines. A single INTEGER primary key is the rowid, which SQLite fills; the
// length of a text column is the number in its declared type, as in varchar(150); that of datetime(6) is a
// precision. SQLite does not list its checks, so the checks query returns the CREATE TABLE statement and
// checksFromSQL takes the clauses out of it.
func sqliteQueries() queries {
	return queries{
		columns: "SELECT m.name, p.name, lower(trim(CASE WHEN instr(p.type,'(')>0 " +
			"THEN substr(p.type,1,instr(p.type,'(')-1) ELSE p.type END)), " +
			"CASE WHEN p.\"notnull\"=0 AND p.pk=0 THEN 'YES' ELSE 'NO' END, " +
			"CASE WHEN p.pk>0 THEN 'PRI' ELSE '' END, " +
			"CASE WHEN p.pk=1 AND upper(p.type)='INTEGER' AND " +
			"(SELECT count(*) FROM pragma_table_info(m.name) k WHERE k.pk>0)=1 THEN 'auto' ELSE '' END, " +
			"CASE WHEN instr(p.type,'(')>0 AND (p.type LIKE '%char%' OR p.type LIKE '%text%') THEN " +
			"CAST(substr(p.type,instr(p.type,'(')+1) AS INTEGER) ELSE 0 END " +
			"FROM sqlite_master m JOIN pragma_table_info(m.name) p WHERE " + sqliteUserTables +
			" ORDER BY m.name, p.cid",
		// Only foreign keys of one column: the generator draws one parent column per key.
		fks: "SELECT m.name, f.\"from\", f.\"table\", coalesce(f.\"to\",'') " +
			"FROM sqlite_master m JOIN pragma_foreign_key_list(m.name) f WHERE " + sqliteUserTables +
			" AND (SELECT count(*) FROM pragma_foreign_key_list(m.name) g WHERE g.id=f.id)=1 " +
			"ORDER BY m.name, f.\"from\"",
		uniques: "SELECT m.name, i.name, c.name FROM sqlite_master m JOIN pragma_index_list(m.name) i " +
			"JOIN pragma_index_info(i.name) c WHERE " + sqliteUserTables +
			" AND i.\"unique\"=1 AND i.origin<>'pk' AND c.name IS NOT NULL ORDER BY m.name, i.name, c.seqno",
		checks: "SELECT m.name, replace(replace(replace(m.sql,char(13),' '),char(10),' '),char(9),' ') " +
			"FROM sqlite_master m WHERE " + sqliteUserTables + " AND m.sql LIKE '%CHECK%'",
		checksOf: checksFromSQL,
	}
}

// checksFromSQL turns rows "table<TAB>CREATE TABLE ..." into rows "table<TAB>clause", one per CHECK.
func checksFromSQL(out string) string {
	var sb strings.Builder
	for _, f := range rows(out) {
		if len(f) < 2 {
			continue
		}
		for _, clause := range checkClauses(strings.Join(f[1:], " ")) {
			sb.WriteString(f[0] + "\t" + clause + "\n")
		}
	}
	return sb.String()
}

// checkClauses returns what is between the parentheses of every CHECK of a statement.
func checkClauses(sql string) []string {
	var out []string
	upper := strings.ToUpper(sql)
	for from := 0; ; {
		i := strings.Index(upper[from:], "CHECK")
		if i < 0 {
			return out
		}
		start := from + i
		from = start + len("CHECK")
		if start > 0 && isIdentByte(sql[start-1]) || from < len(sql) && isIdentByte(sql[from]) {
			continue
		}
		open := from
		for open < len(sql) && sql[open] == ' ' {
			open++
		}
		if open >= len(sql) || sql[open] != '(' {
			continue
		}
		end := closing(sql, open)
		if end < 0 {
			return out
		}
		out = append(out, strings.TrimSpace(sql[open+1:end]))
		from = end + 1
	}
}

// closing returns the index of the parenthesis that closes the one at open, skipping quoted text; -1 when none.
func closing(sql string, open int) int {
	depth := 0
	for i := open; i < len(sql); i++ {
		switch c := sql[i]; c {
		case '\'', '"', '`':
			j := strings.IndexByte(sql[i+1:], c)
			if j < 0 {
				return -1
			}
			i += j + 1 // a doubled quote is two quoted runs back to back, so it needs no special case
		case '(':
			depth++
		case ')':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}

func isIdentByte(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
}
