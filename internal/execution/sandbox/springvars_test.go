package sandbox

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// HU-EJE-06: a Spring application gets the secrets that its properties read from the environment, and its tables when
// nothing in the project creates them (AmmaPickles-Ecommerce).
func TestEJE06_VariablesOfSpring(t *testing.T) {
	const properties = "# ${COMMENTED}\njwt.secret=${JWT_SECRET:}\ndb.password=${DB_PASS:x}\n" +
		"mail.from=${MAIL_FROM:a@b.c}\nmail.key=${BREVO_USER:}\napp.url=${APP_URL}\ndb.user=${MYSQL_USER}\n"
	names := func(files map[string]string) map[string]string {
		dir := t.TempDir()
		files["src/main/java/shop/User.java"] = "package shop;\nimport jakarta.persistence.Entity;\n"
		for name, text := range files {
			p := filepath.Join(dir, filepath.FromSlash(name))
			require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o750))
			require.NoError(t, os.WriteFile(p, []byte(text), 0o600))
		}
		vars, err := RequiredVars(dir, ".")
		require.NoError(t, err)
		out := map[string]string{}
		for _, v := range vars {
			out[v.Key] = v.Value
		}
		return out
	}
	const file = "src/main/resources/application.properties"

	assert.Equal(t, map[string]string{"JWT_SECRET": "", "MYSQL_USER": "", ddlAuto: "update"},
		names(map[string]string{file: properties + "spring.jpa.hibernate.ddl-auto=none\n"}))
	assert.Empty(t, names(map[string]string{file: "spring.jpa.hibernate.ddl-auto=update\n"}))
	assert.Empty(t, names(map[string]string{file: "",
		"src/main/resources/db/migration/V1__a.sql": "CREATE TABLE a (b int);"}))
}
