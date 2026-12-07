package ca

import "path"

// ContainerCAPath is where the certificate is mounted inside the containers of the system.
const ContainerCAPath = "/etc/bunji/ca.pem"

// phpIni is the file that makes PHP trust the authority; it is mounted in the scan directory of the official image.
const (
	PHPIniName   = "99-bunji-ca.ini"
	PHPIniPath   = "/usr/local/etc/php/conf.d/" + PHPIniName
	phpIniSource = "openssl.cafile=" + ContainerCAPath + "\ncurl.cainfo=" + ContainerCAPath + "\n"
)

// Trust says how the containers of a language come to trust the authority (CA-SIM-01.2): the variables, the files
// to mount and, for Java, the command that imports it into the Java trust store before the application starts.
type Trust struct {
	// Env are the variables to set in the container.
	Env map[string]string
	// Files maps the path inside the container to the content of a file to mount there (read only).
	Files map[string][]byte
	// PreStart is a shell command to run before the application starts, or "".
	PreStart string
}

// TrustFor returns the trust setup for a component of the given language (php, java, node, javascript, typescript,
// python). The certificate itself is mounted at ContainerCAPath by the caller; Files has what else is needed.
func TrustFor(language string) Trust {
	t := Trust{Env: map[string]string{
		// Read by OpenSSL based clients, Go and curl, which covers the operating system store.
		"SSL_CERT_FILE": ContainerCAPath, "CURL_CA_BUNDLE": ContainerCAPath,
	}}
	switch language {
	case "node", "javascript", "typescript":
		t.Env["NODE_EXTRA_CA_CERTS"] = ContainerCAPath
	case "python":
		t.Env["REQUESTS_CA_BUNDLE"] = ContainerCAPath
	case "php":
		t.Files = map[string][]byte{PHPIniPath: []byte(phpIniSource)}
	case "java":
		t.PreStart = "keytool -importcert -noprompt -cacerts -storepass changeit -alias bunji-sandbox -file " +
			ContainerCAPath
	}
	return t
}

// ContainerDir returns the directory of the mounted certificate.
func ContainerDir() string { return path.Dir(ContainerCAPath) }
