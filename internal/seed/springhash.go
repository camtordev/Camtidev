package seed

import "regexp"

// springHash uses the library of the application itself, which its own file has inside.
const springHash = `set -e; f=$(find "$PWD" -maxdepth 5 \( -name "*.jar" -o -name "*.war" \) -size +2000k ` +
	`-not -path "*/.m2/*" -not -path "*/.gradle/*" | xargs ls -S | head -n 1); d=$(mktemp -d); cd "$d"; jar xf "$f"; ` +
	`printf "%s" "$0" > H.java; p="$d/BOOT-INF/lib/*:$d/WEB-INF/lib/*:$d"; javac -cp "$p" H.java; java -cp "$p" H`

// springCode is the program of springHash; the kind is the mark that a delegating encoder writes before the password.
func springCode(kind string) []string {
	return []string{"sh", "-c", springHash, `public class H { public static void main(String[] a) { ` +
		`System.out.println("` +
		hashMark + kind + `" + new org.springframework.security.crypto.bcrypt.BCryptPasswordEncoder()` +
		`.encode(System.getenv("BUNJI_PASSWORD"))); } }`}
}

var (
	springBCrypt     = regexp.MustCompile(`\bnew\s+BCryptPasswordEncoder\b`)
	springDelegating = regexp.MustCompile(`\bPasswordEncoderFactories\b`)
)

// springHasher returns how the Spring application at dir keeps a password, or nil. The other encoders have parameters
// that only the application knows, so nothing is guessed.
func springHasher(dir string) []string {
	var bcrypt, delegating bool
	eachSource(dir, func(ext string, read func() []byte) {
		if ext == ".java" {
			code := read()
			bcrypt, delegating = bcrypt || springBCrypt.Match(code), delegating || springDelegating.Match(code)
		}
	})
	switch {
	case delegating:
		return springCode("{bcrypt}")
	case bcrypt:
		return springCode("")
	}
	return nil
}
