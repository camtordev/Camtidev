package workbench

import "regexp"

// checksOff matches the usual ways to turn off a check of the origin of what is installed or of who answers. A model
// proposes them when the check is what fails, and then nobody would know what the sandbox runs.
var checksOff = regexp.MustCompile(`(?i)NODE_TLS_REJECT_UNAUTHORIZED\W+0|ATTESTATIONS?\W+(?:=\s*)?(?:false|0|no|off)|` +
	`(?:strict-?ssl|SSL_?VERIFY|ssl_verify_mode|verify_ssl|PARANOID)\W+(?:=\s*)?(?:false|0|no|off|none)|` +
	`GIT_SSL_NO_VERIFY|PYTHONHTTPSVERIFY|--trusted-host|PIP_TRUSTED_HOST|--no-check-certificate|` +
	`--allow-unauthenticated|--insecure\b|\bcurl\b[^|;&]*\s-\w*k\b|disable-tls|GONOSUMCHECK|GONOSUMDB|` +
	`GOFLAGS\W+-insecure|--no-gpg-check|` +
	`AllowInsecureRepositories`)

// DisablesChecks reports whether some of the texts turns off a check of security.
func DisablesChecks(texts ...string) bool {
	for _, t := range texts {
		if checksOff.MatchString(t) {
			return true
		}
	}
	return false
}
