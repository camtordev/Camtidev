package cascade

import (
	"os"
	"path/filepath"
	"regexp"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

var (
	// pomJava matches the version of Java that a pom.xml declares, as "1.8", "8" or "17".
	pomJava = regexp.MustCompile(
		`<(?:java\.version|maven\.compiler\.release|maven\.compiler\.source)>\s*(?:1\.)?(\d+)\s*<`)
	// pomCompiler matches the compiler of the computer of the author, which no other one has.
	pomCompiler = regexp.MustCompile(`<executable>\s*[A-Za-z]:\\[^<]*javac[^<]*</executable>`)
)

// withoutCompiler builds with the compiler of the image. No option of Maven wins over the path written in pom.xml, so
// the line is removed from the copy inside the image: the project is never touched. Railpack drops the quotes of a
// command, so it has none.
const withoutCompiler = `sed -i /executable.*javac/d pom.xml && `

// configureJava builds the Maven components with the Java that their pom.xml declares: Railpack uses its own, and the
// annotation processors of an older project stop with it.
func configureJava(rc *recipe.Recipe, src string) {
	for i := range rc.Components {
		c := &rc.Components[i]
		if c.Language != "java" {
			continue
		}
		dir := filepath.Join(src, filepath.FromSlash(c.Path))
		data, err := os.ReadFile(filepath.Join(dir, "pom.xml"))
		if err != nil {
			continue
		}
		pom := string(data)
		if m := pomJava.FindStringSubmatch(pom); m != nil {
			setVar(&c.BuildEnv, runtimeVars["java"], m[1])
		}
		if pomCompiler.MatchString(pom) {
			setVar(&c.BuildEnv, railpackBuildCmd, withoutCompiler+maven(dir)+" -B -DskipTests clean install")
		}
	}
}

// maven returns the wrapper of the project at dir, when it has one with its folder, or the Maven of the image.
func maven(dir string) string {
	for _, f := range []string{"mvnw", filepath.Join(".mvn", "wrapper", "maven-wrapper.properties")} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return "mvn"
		}
	}
	return "sh mvnw"
}
