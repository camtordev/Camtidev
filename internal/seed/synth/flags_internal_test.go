package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// CA-DAT-03.1: the generated data does not hide the system: nothing is closed, blocked or deleted, and most of it is
// published (tech-blog was under maintenance).
func TestDAT03_1_FlagsThatHide(t *testing.T) {
	g := newGen(1, "es")
	count := func(name string) int {
		n := 0
		for range 200 {
			if g.byName("bool", Column{Name: name, Type: "boolean"}).(bool) {
				n++
			}
		}
		return n
	}
	for _, name := range []string{"under_maintenance", "is_blocked", "Deleted", "inactive"} {
		assert.Zero(t, count(name), name)
	}
	for _, name := range []string{"is_published", "active", "habilitado"} {
		assert.Greater(t, count(name), 120, name)
		assert.Less(t, count(name), 200, name)
	}
	assert.InDelta(t, 100, count("gift"), 40)
	gen, ok := kindOf(Column{Name: "blocked", Type: "tinyint"})
	assert.True(t, ok)
	assert.Equal(t, "bool", gen)
	gen, _ = kindOf(Column{Name: "age", Type: "tinyint"})
	assert.Equal(t, "int", gen)
}

// CA-DAT-03.1: no generated record is deleted from its birth, which left empty every list of a Laravel with soft
// deletes (crud_application); the other moments keep their dates.
func TestDAT03_1_NothingIsBornDeleted(t *testing.T) {
	g := newGen(1, "es")
	for _, name := range []string{"deleted_at", "deletedAt", "discarded_at", "banned_at"} {
		assert.Nil(t, g.value("datetime", Column{Name: name, Type: "timestamp", Nullable: true}), name)
	}
	assert.NotNil(t, g.value("datetime", Column{Name: "deleted_at", Type: "timestamp"}), "it must have one")
	assert.NotNil(t, g.value("datetime", Column{Name: "created_at", Type: "timestamp", Nullable: true}))
}
