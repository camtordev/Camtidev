package synth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// CA-DAT-04.1: people sign in with a document or a code where there is no name of user (srmXhealthsync). With an
// address of mail it is the address, and with two codes nothing says which.
func TestDAT04_1_ColumnOfTheLogin(t *testing.T) {
	text := func(names ...string) Table {
		t := Table{PK: []string{"id"}, Columns: []Column{{Name: "id", Type: "text"}}}
		for _, n := range names {
			t.Columns = append(t.Columns, Column{Name: n, Type: "text"})
		}
		return t
	}
	patient := text("email", "name", "aadharno", "contactno")
	patient.Uniques = [][]string{{"id"}, {"email"}, {"aadharno"}}
	named := func(t Table, login string) string {
		if c := loginColumn(t, login); c != nil {
			return c.Name
		}
		return ""
	}

	assert.Equal(t, "aadharno", named(patient, "123456789012"))
	assert.Equal(t, "email", named(patient, "ana@example.com"))
	patient.Uniques = append(patient.Uniques, []string{"name"})
	assert.Equal(t, "email", named(patient, "123456789012"))
	doctor := text("email", "name", "userId", "licenceNo")
	doctor.Uniques = [][]string{{"userId"}, {"licenceNo"}}
	assert.Equal(t, "userId", named(doctor, "demo.doctor"))
	user := text("email", "username", "code")
	user.Uniques = [][]string{{"code"}}
	assert.Equal(t, "username", named(user, "ana"))
	require.Nil(t, codeColumn(text("code")))
}
