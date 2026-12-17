//go:build unix

package pack

import (
	"os"
	"strconv"
	"syscall"
)

// DockerSocket is the socket the socket proxy of a deployment with sessions mounts.
const DockerSocket = "/var/run/docker.sock"

// dockerGID is the group of the Docker socket, which the socket proxy joins to read it without root.
func dockerGID() (string, bool) {
	fi, err := os.Stat(DockerSocket)
	if err != nil {
		return "", false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return "", false
	}
	return strconv.FormatUint(uint64(st.Gid), 10), true
}
