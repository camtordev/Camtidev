//go:build !unix

package pack

// DockerSocket is the socket the socket proxy of a deployment with sessions mounts.
const DockerSocket = "/var/run/docker.sock"

// dockerGID is unknown outside Unix; a deployment with sessions then fails with the message of compose.
func dockerGID() (string, bool) { return "", false }
