package sandbox

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// NextAuth, the login of most applications of Next.js, needs to know the address of the application. The author sets it
// in a file that is not in the repository, and without it the login goes back to another place and what the code asks
// to itself fails (PhoneCareHub).

const nextAuthURL = "NEXTAUTH_URL"

var (
	nextAuthPackage = regexp.MustCompile(`"next-auth"\s*:`)
	// joinedURL matches the address written right before a path, which then has to end in "/".
	joinedURL = regexp.MustCompile(`\bprocess\.env\.NEXTAUTH_URL!?\}\w`)
)

// usesNextAuth reports whether the application at root signs in with NextAuth.
func usesNextAuth(root string) bool {
	manifest, err := os.ReadFile(filepath.Join(root, "package.json"))
	return err == nil && nextAuthPackage.Match(manifest)
}

// nextAuthVar is the variable with the address, as the code joins it.
func nextAuthVar(joined bool) Var {
	if joined {
		return Var{Key: nextAuthURL, Value: "/"}
	}
	return Var{Key: nextAuthURL}
}

// nextAuthVars points the application to itself, keeping the "/" at the end. For the browser NextAuth takes the address
// of each request, since the sandbox and the replica open the application at different ones.
func nextAuthVars(vars map[string]string, port int) {
	v, ok := vars[nextAuthURL]
	if !ok || port == 0 {
		return
	}
	vars[nextAuthURL] = "http://localhost:" + strconv.Itoa(port)
	if strings.HasSuffix(v, "/") {
		vars[nextAuthURL] += "/"
	}
	vars["AUTH_TRUST_HOST"] = "true"
}
