package cascade

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// HU-EJE-02: a Maven project is built with the Java of its pom.xml, and with the compiler of the image when the pom
// names the one of the computer of its author (OnlineShop).
func TestEJE02_JavaOfThePom(t *testing.T) {
	src := write(t, t.TempDir(), map[string]string{
		"old/pom.xml": "<java.version>1.8</java.version>\n" +
			`<executable>C:\Program Files\Java\jdk1.8.0_251\bin\javac.exe</executable>`,
		"new/pom.xml":  "<maven.compiler.source>17</maven.compiler.source><executable>java</executable>",
		"bare/pom.xml": "<project/>"})
	rc := recipe.Recipe{Components: []recipe.Component{{Path: "old", Language: "java"},
		{Path: "new", Language: "java"}, {Path: "bare", Language: "java"}}}

	configureJava(&rc, src)

	assert.Equal(t, map[string]string{"RAILPACK_JDK_VERSION": "8",
		"RAILPACK_BUILD_CMD": "sed -i '/<executable>.*javac/d' pom.xml && mvn -B -DskipTests clean install"},
		rc.Components[0].BuildEnv)
	assert.Equal(t, map[string]string{"RAILPACK_JDK_VERSION": "17"}, rc.Components[1].BuildEnv)
	assert.Empty(t, rc.Components[2].BuildEnv)
}
