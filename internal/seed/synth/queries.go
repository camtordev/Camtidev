package synth

import "fmt"

type queries struct {
	columns, fks, uniques, checks string
	// checksOf turns the output of checks into rows "table<TAB>clause" when the engine cannot list them; may be nil.
	checksOf func(out string) string
}

func queriesFor(engine, db string) (queries, error) {
	switch engine {
	case EngineMySQL:
		return mysqlQueries(db), nil
	case EnginePostgres:
		return postgresQueries(), nil
	case EngineSQLite:
		return sqliteQueries(), nil
	default:
		return queries{}, fmt.Errorf("synth: engine %q is not supported", engine)
	}
}

// Every query returns the same columns for every engine, so one parser serves them; the last ones may be missing.
func mysqlQueries(db string) queries {
	return queries{
		columns: "SELECT table_name, column_name, data_type, is_nullable, IF(column_key='PRI','PRI',''), " +
			"IF(extra LIKE '%auto_increment%','auto',''), IFNULL(character_maximum_length,0), " +
			"IF(data_type='decimal', numeric_precision-numeric_scale, ''), " +
			"IF(data_type IN ('enum','set'), column_type, '') " +
			"FROM information_schema.columns WHERE table_schema='" + db + "' ORDER BY table_name, ordinal_position",
		fks: "SELECT table_name, column_name, referenced_table_name, referenced_column_name " +
			"FROM information_schema.key_column_usage WHERE table_schema='" + db + "' " +
			"AND referenced_table_name IS NOT NULL ORDER BY table_name, constraint_name, ordinal_position",
		uniques: "SELECT table_name, index_name, column_name FROM information_schema.statistics " +
			"WHERE table_schema='" + db + "' AND non_unique=0 AND index_name<>'PRIMARY' " +
			"ORDER BY table_name, index_name, seq_in_index",
		checks: "SELECT tc.table_name, cc.check_clause FROM information_schema.table_constraints tc " +
			"JOIN information_schema.check_constraints cc ON cc.constraint_name=tc.constraint_name " +
			"AND cc.constraint_schema=tc.constraint_schema WHERE tc.constraint_type='CHECK' " +
			"AND tc.table_schema='" + db + "'",
	}
}

func postgresQueries() queries {
	return queries{
		columns: "SELECT c.table_name, c.column_name, c.data_type, c.is_nullable, " +
			"CASE WHEN pk.column_name IS NULL THEN '' ELSE 'PRI' END, " +
			"CASE WHEN c.column_default LIKE 'nextval%' OR c.is_identity='YES' THEN 'auto' ELSE '' END, " +
			"COALESCE(c.character_maximum_length,0), CASE WHEN c.data_type='numeric' " +
			"THEN COALESCE((c.numeric_precision-c.numeric_scale)::text, '') ELSE '' END, " +
			"COALESCE((SELECT string_agg(quote_literal(e.enumlabel), ',' ORDER BY e.enumsortorder) FROM pg_enum e " +
			"JOIN pg_type y ON y.oid=e.enumtypid JOIN pg_namespace s ON s.oid=y.typnamespace " +
			"WHERE c.data_type='USER-DEFINED' AND y.typname=c.udt_name AND s.nspname=c.udt_schema), '') " +
			"FROM information_schema.columns c LEFT JOIN (" +
			"SELECT k.table_name, k.column_name FROM information_schema.table_constraints t " +
			"JOIN information_schema.key_column_usage k ON k.constraint_name=t.constraint_name " +
			"AND k.table_schema=t.table_schema WHERE t.constraint_type='PRIMARY KEY' AND t.table_schema='public') pk " +
			"ON pk.table_name=c.table_name AND pk.column_name=c.column_name " +
			"WHERE c.table_schema='public' ORDER BY c.table_name, c.ordinal_position",
		fks: "SELECT kcu.table_name, kcu.column_name, ccu.table_name, ccu.column_name " +
			"FROM information_schema.table_constraints tc JOIN information_schema.key_column_usage kcu " +
			"ON tc.constraint_name=kcu.constraint_name AND tc.table_schema=kcu.table_schema " +
			"JOIN information_schema.constraint_column_usage ccu ON ccu.constraint_name=tc.constraint_name " +
			"AND ccu.table_schema=tc.table_schema WHERE tc.constraint_type='FOREIGN KEY' " +
			"AND tc.table_schema='public' " +
			"ORDER BY kcu.table_name, kcu.column_name",
		// The unique indexes, not only the UNIQUE constraints: Prisma, Django and others declare a unique column
		// as CREATE UNIQUE INDEX, which information_schema.table_constraints does not list. Every UNIQUE
		// constraint has its index, so this covers both.
		uniques: "SELECT t.relname, i.relname, a.attname FROM pg_index x " +
			"JOIN pg_class i ON i.oid=x.indexrelid JOIN pg_class t ON t.oid=x.indrelid " +
			"JOIN pg_namespace n ON n.oid=t.relnamespace " +
			"JOIN LATERAL unnest(x.indkey) WITH ORDINALITY AS k(attnum, ord) ON true " +
			"JOIN pg_attribute a ON a.attrelid=t.oid AND a.attnum=k.attnum " +
			"WHERE x.indisunique AND NOT x.indisprimary AND n.nspname='public' " +
			"ORDER BY t.relname, i.relname, k.ord",
		checks: "SELECT conrelid::regclass::text, pg_get_constraintdef(oid) FROM pg_constraint " +
			"WHERE contype='c' AND connamespace='public'::regnamespace",
	}
}
