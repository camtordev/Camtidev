package dbclone_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/camtordev/bunji/internal/dbclone"
)

// T-EXP-04 support: the PostgreSQL snapshot dumps the live database and restores it in place, in one transaction.
func TestEXP04_PostgresSnapshotCommands(t *testing.T) {
	r := &runner{}
	s, err := dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EnginePostgres, Runner: r, Database: "app",
		User: "sandbox"})
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(context.Background()))
	require.NoError(t, s.Restore(context.Background()))
	assert.Equal(t, []string{
		"pg_dump -U sandbox -d app -Fc -f /tmp/bunji-explore.dump",
		"pg_restore -U sandbox -d app --clean --if-exists --single-transaction --no-owner /tmp/bunji-explore.dump",
	}, r.cmds)
}

// T-EXP-04 support: the MySQL snapshot uses the configured dump program and loads the dump back.
func TestEXP04_MySQLSnapshotCommands(t *testing.T) {
	r := &runner{}
	s, err := dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EngineMySQL, Runner: r, Database: "app",
		Password: "pw", Dir: "/var/tmp", DumpCommand: "mariadb-dump"})
	require.NoError(t, err)
	require.NoError(t, s.Snapshot(context.Background()))
	require.NoError(t, s.Restore(context.Background()))
	assert.Equal(t, []string{
		"sh -c mariadb-dump --single-transaction --routines --triggers --add-drop-table -uroot -ppw app > " +
			"/var/tmp/bunji-explore.sql",
		"sh -c mysql -uroot -ppw app < /var/tmp/bunji-explore.sql",
	}, r.cmds)
}

func TestEXP04_SnapshotNeedsEngineAndRunner(t *testing.T) {
	_, err := dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EngineSQLite, Runner: &runner{}})
	assert.Error(t, err)
	_, err = dbclone.NewSnapshotter(dbclone.Config{Engine: dbclone.EnginePostgres})
	assert.Error(t, err)
}
