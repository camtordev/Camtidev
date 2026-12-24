package replica

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// SessionPrefix starts the name of every session container and volume; the guard only lets the
// replica start, stop, inspect and remove those.
const SessionPrefix = "bunji-s-"

// DefaultCapabilities are the capabilities a session container keeps after dropping all: enough for
// the usual web images to switch user and bind their port.
var DefaultCapabilities = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID", "NET_BIND_SERVICE"}

// GuardConfig configures the Docker guard.
type GuardConfig struct {
	// Upstream is the restricted socket proxy (wollomatic/socket-proxy).
	Upstream *url.URL
	// Images are the only images a session container may use, by ID or digest.
	Images []string
	// Capabilities are the capabilities a session container may add; empty means DefaultCapabilities.
	Capabilities []string
	// ExecPrefix is the name prefix of the containers the replica may run commands in: the database
	// of the deployment, to clone it.
	ExecPrefix string
	// Runtime, when set, is the runtime every session container must use (runsc for gVisor).
	Runtime string
	// Network, when set, is the only network a session container may join: the internal network of the
	// system, with no way out.
	Network string
	// DNS are the resolvers a session container must use, exactly: the simulators of the deployment, or none.
	DNS []string
}

// guardRoutes are the calls the replica needs, by method; anything else is refused (CA-REP-11.1).
func guardRoutes(execPrefix string) map[string]*regexp.Regexp {
	v := `^/v1\.\d+/`
	s := regexp.QuoteMeta(SessionPrefix) + `[a-z0-9]+`
	e := regexp.QuoteMeta(execPrefix) + `[a-zA-Z0-9_.-]*`
	return map[string]*regexp.Regexp{
		http.MethodGet: regexp.MustCompile(v + `(_ping|version|info|containers/json|containers/` + s +
			`/json|exec/[a-f0-9]+/json)$`),
		http.MethodHead: regexp.MustCompile(v + `_ping$`),
		http.MethodPost: regexp.MustCompile(v + `(containers/create|containers/` + s + `/(start|stop|kill)|` +
			`containers/` + e + `/exec|exec/[a-f0-9]+/start)$`),
		http.MethodDelete: regexp.MustCompile(v + `(containers|volumes)/` + s + `$`),
	}
}

// WollomaticFlags are the flags of wollomatic/socket-proxy with the same allow-list as the guard, so
// the socket stays restricted even if the guard is bypassed.
func WollomaticFlags(execPrefix string) []string {
	routes := guardRoutes(execPrefix)
	flags := make([]string, 0, len(routes))
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodDelete} {
		flags = append(flags, "-allow"+m+"="+routes[m].String())
	}
	return flags
}

type dockerGuard struct {
	cfg    GuardConfig
	routes map[string]*regexp.Regexp
	proxy  *httputil.ReverseProxy
}

// NewDockerGuard returns the handler that stands between the replica and the socket proxy: it lets
// through only the calls of guardRoutes and only session containers that are hardened (CA-REP-11.2).
func NewDockerGuard(cfg GuardConfig) (http.Handler, error) {
	if cfg.Upstream == nil || cfg.ExecPrefix == "" || len(cfg.Images) == 0 {
		return nil, fmt.Errorf("%w: docker guard needs an upstream, an exec prefix and images", ErrInvalidOptions)
	}
	if len(cfg.Capabilities) == 0 {
		cfg.Capabilities = DefaultCapabilities
	}
	up := cfg.Upstream
	g := &dockerGuard{cfg: cfg, routes: guardRoutes(cfg.ExecPrefix)}
	g.proxy = &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) { r.SetURL(up) }, FlushInterval: -1}
	return g, nil
}

func (g *dockerGuard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	re, ok := g.routes[r.Method]
	if !ok || !re.MatchString(r.URL.Path) {
		http.Error(w, `{"message":"bunji guard: call not allowed"}`, http.StatusForbidden)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/containers/create") {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			http.Error(w, `{"message":"bunji guard: bad body"}`, http.StatusBadRequest)
			return
		}
		clean, err := g.checkCreate(r.URL.Query().Get("name"), body)
		if err != nil {
			msg, _ := json.Marshal(map[string]string{"message": "bunji guard: " + err.Error()})
			http.Error(w, string(msg), http.StatusForbidden)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(clean))
		r.ContentLength = int64(len(clean))
	}
	g.proxy.ServeHTTP(w, r)
}

// checkCreate refuses a container that is not a hardened session container. It returns the request
// encoded again from the fields it checked, so a field the guard does not know (VolumesFrom, Sysctls,
// CgroupnsMode...) never reaches Docker.
func (g *dockerGuard) checkCreate(name string, body []byte) ([]byte, error) {
	if !strings.HasPrefix(name, SessionPrefix) {
		return nil, fmt.Errorf("container name must start with %s", SessionPrefix)
	}
	var spec ContainerSpec
	if err := json.Unmarshal(body, &spec); err != nil {
		return nil, fmt.Errorf("invalid create request: %w", err)
	}
	if !slices.Contains(g.cfg.Images, spec.Image) {
		return nil, fmt.Errorf("image %s is not part of the package", spec.Image)
	}
	if g.cfg.Runtime != "" && spec.HostConfig.Runtime != g.cfg.Runtime {
		return nil, fmt.Errorf("runtime must be %s", g.cfg.Runtime)
	}
	if !slices.Equal(spec.HostConfig.DNS, g.cfg.DNS) {
		return nil, fmt.Errorf("the resolvers are not the ones of the package")
	}
	if err := g.checkNetwork(spec); err != nil {
		return nil, err
	}
	if err := checkHost(spec.HostConfig); err != nil {
		return nil, err
	}
	if err := checkLists(spec.HostConfig, g.cfg.Capabilities); err != nil {
		return nil, err
	}
	return json.Marshal(spec)
}

// checkNetwork keeps the container on the configured network.
func (g *dockerGuard) checkNetwork(spec ContainerSpec) error {
	if g.cfg.Network == "" {
		return nil
	}
	if spec.HostConfig.NetworkMode != g.cfg.Network {
		return fmt.Errorf("network must be %s", g.cfg.Network)
	}
	if spec.Networking != nil {
		for name := range spec.Networking.EndpointsConfig {
			if name != g.cfg.Network {
				return fmt.Errorf("network %s is not allowed", name)
			}
		}
	}
	return nil
}

// checkHost checks the isolation of a session container: no privileges, no host namespaces, no bind
// mounts, all capabilities dropped and limits.
func checkHost(h HostConfig) error {
	switch {
	case h.Privileged:
		return fmt.Errorf("privileged containers are not allowed")
	case len(h.Binds) > 0:
		return fmt.Errorf("bind mounts are not allowed")
	case len(h.Devices) > 0:
		return fmt.Errorf("devices are not allowed")
	case h.NetworkMode == "host" || strings.HasPrefix(h.NetworkMode, "container:") ||
		h.PidMode != "" || h.IpcMode != "" || h.UsernsMode != "":
		return fmt.Errorf("host namespaces are not allowed")
	case !slices.Contains(h.CapDrop, "ALL"):
		return fmt.Errorf("capabilities must drop ALL")
	case h.Memory <= 0 || h.NanoCPUs <= 0 || h.PidsLimit == nil || *h.PidsLimit <= 0:
		return fmt.Errorf("memory, CPU and process limits are required")
	}
	return nil
}

// checkLists checks the security options (no new privileges, the default seccomp and AppArmor profiles), the added
// capabilities and the mounts.
func checkLists(h HostConfig, allowed []string) error {
	if !slices.Contains(h.SecurityOpt, "no-new-privileges") && !slices.Contains(h.SecurityOpt,
		"no-new-privileges:true") {
		return fmt.Errorf("no-new-privileges is required")
	}
	for _, o := range h.SecurityOpt {
		if strings.Contains(o, "unconfined") {
			return fmt.Errorf("security option %q is not allowed", o)
		}
	}
	for _, c := range h.CapAdd {
		if !slices.Contains(allowed, strings.TrimPrefix(strings.ToUpper(c), "CAP_")) {
			return fmt.Errorf("capability %s is not allowed", c)
		}
	}
	for _, m := range h.Mounts {
		if m.Type != "volume" || !strings.HasPrefix(m.Source, SessionPrefix) {
			return fmt.Errorf("only %s volumes may be mounted", SessionPrefix)
		}
	}
	return nil
}
