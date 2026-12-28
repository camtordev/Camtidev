package treesitter_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Encargo 6: the column of JPA that the database keeps unique is a rule of its field; unique = false, or another
// option of @Column, says nothing.
func TestANA03_2_SpringUniqueColumn(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "main", "java")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "pom.xml"),
		[]byte("<project><artifactId>spring-boot-starter-web</artifactId></project>"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Customer.java"), []byte(`@Entity
class Customer {
  @Column(nullable = false, unique = true)
  private String email;
  @Column(unique = false)
  private String name;
  @Column(length = 20)
  private String phone;
}
`), 0o600))

	got := map[string]bool{}
	for _, f := range extract(t, root).Facts {
		got[f.Subject+" "+f.Predicate] = true
	}

	assert.True(t, got["field:Customer.email rule:unique"])
	assert.False(t, got["field:Customer.name rule:unique"])
	assert.False(t, got["field:Customer.phone rule:unique"])
}
