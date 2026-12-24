package replica

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// DockerAPIVersion is the Docker Engine API version the replica speaks; Docker 25 and later accept it.
const DockerAPIVersion = "v1.44"

// ErrDocker reports a refused or failed call to the Docker API.
var ErrDocker = errors.New("replica: docker")

// ContainerSpec is the part of the Docker create request the replica uses.
type ContainerSpec struct {
	Image        string              `json:"Image"`
	Env          []string            `json:"Env,omitempty"`
	Cmd          []string            `json:"Cmd,omitempty"`
	Entrypoint   []string            `json:"Entrypoint,omitempty"`
	WorkingDir   string              `json:"WorkingDir,omitempty"`
	User         string              `json:"User,omitempty"`
	Labels       map[string]string   `json:"Labels,omitempty"`
	HostConfig   HostConfig          `json:"HostConfig"`
	Networking   *NetworkingConfig   `json:"NetworkingConfig,omitempty"`
	ExposedPorts map[string]struct{} `json:"ExposedPorts,omitempty"`
}

// HostConfig holds the isolation and limits of a container (CA-REP-11.2).
type HostConfig struct {
	Privileged     bool     `json:"Privileged"`
	Binds          []string `json:"Binds,omitempty"`
	Mounts         []Mount  `json:"Mounts,omitempty"`
	CapAdd         []string `json:"CapAdd,omitempty"`
	CapDrop        []string `json:"CapDrop,omitempty"`
	SecurityOpt    []string `json:"SecurityOpt,omitempty"`
	NetworkMode    string   `json:"NetworkMode,omitempty"`
	PidMode        string   `json:"PidMode,omitempty"`
	IpcMode        string   `json:"IpcMode,omitempty"`
	UsernsMode     string   `json:"UsernsMode,omitempty"`
	Devices        []any    `json:"Devices,omitempty"`
	Memory         int64    `json:"Memory,omitempty"`
	NanoCPUs       int64    `json:"NanoCpus,omitempty"`
	PidsLimit      *int64   `json:"PidsLimit,omitempty"`
	Runtime        string   `json:"Runtime,omitempty"`
	ReadonlyRootfs bool     `json:"ReadonlyRootfs,omitempty"`
	DNS            []string `json:"Dns,omitempty"`
}

// Mount is a mount of a container.
type Mount struct {
	Type   string `json:"Type"`
	Source string `json:"Source"`
	Target string `json:"Target"`
}

// NetworkingConfig attaches a container to networks at creation.
type NetworkingConfig struct {
	EndpointsConfig map[string]EndpointSettings `json:"EndpointsConfig"`
}

// EndpointSettings are the settings of a network endpoint.
type EndpointSettings struct {
	Aliases []string `json:"Aliases,omitempty"`
}

// ContainerInfo is what the replica reads from a container inspect or list.
type ContainerInfo struct {
	ID     string
	Name   string
	Image  string
	Labels map[string]string
	// Networks are the networks the container is attached to, with its address in each.
	Networks map[string]string
	Running  bool
	// Host holds the security settings, as the daemon reports them.
	Host HostConfig
}

// Docker is a minimal client of the Docker Engine API over HTTP: the replica never talks to the
// socket itself, only to the restricted proxy (ADR-025).
type Docker struct {
	// Base is the URL of the proxy, e.g. http://bunji-docker-guard:2375.
	Base *url.URL
	// Client sends the requests; nil uses http.DefaultClient.
	Client *http.Client
}

// NewDocker returns a client for host, a tcp:// or http:// address.
func NewDocker(host string) (*Docker, error) {
	host = strings.Replace(host, "tcp://", "http://", 1)
	u, err := url.Parse(host)
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid docker host %q, want tcp://host:port", ErrDocker, host)
	}
	return &Docker{Base: u}, nil
}

func (d *Docker) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("%w: %w", ErrDocker, err)
		}
		rd = bytes.NewReader(b)
	}
	resp, err := d.send(ctx, method, path, query, rd)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if out == nil {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("%w: %s %s: decode: %w", ErrDocker, method, path, err)
	}
	return nil
}

// send sends a request and returns the response of a 2xx status; any other status is an error with
// the message of the daemon or of the proxy.
func (d *Docker) send(ctx context.Context, method, path string, query url.Values, body io.Reader) (*http.Response,
	error) {
	u := d.Base.JoinPath(DockerAPIVersion, path)
	u.RawQuery = query.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDocker, err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := d.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %s %s: %w", ErrDocker, method, path, err)
	}
	if resp.StatusCode/100 == 2 {
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	var e struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(msg, &e) == nil && e.Message != "" {
		msg = []byte(e.Message)
	}
	return nil, fmt.Errorf("%w: %s %s: %d %s", ErrDocker, method, path, resp.StatusCode,
		strings.TrimSpace(string(msg)))
}

// Ping checks that the API answers.
func (d *Docker) Ping(ctx context.Context) error {
	return d.do(ctx, http.MethodGet, "_ping", nil, nil, nil)
}

// Runtimes lists the container runtimes of the daemon, e.g. runc and runsc.
func (d *Docker) Runtimes(ctx context.Context) ([]string, error) {
	var info struct {
		Runtimes map[string]json.RawMessage `json:"Runtimes"`
	}
	if err := d.do(ctx, http.MethodGet, "info", nil, nil, &info); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(info.Runtimes))
	for n := range info.Runtimes {
		names = append(names, n)
	}
	return names, nil
}

// Create creates a container named name and returns its ID.
func (d *Docker) Create(ctx context.Context, name string, spec ContainerSpec) (string, error) {
	var out struct {
		ID string `json:"Id"`
	}
	if err := d.do(ctx, http.MethodPost, "containers/create", url.Values{"name": {name}}, spec, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

// Start starts a container.
func (d *Docker) Start(ctx context.Context, id string) error {
	return d.do(ctx, http.MethodPost, "containers/"+id+"/start", nil, nil, nil)
}

// Stop stops a container, waiting at most a few seconds.
func (d *Docker) Stop(ctx context.Context, id string) error {
	return d.do(ctx, http.MethodPost, "containers/"+id+"/stop", url.Values{"t": {"5"}}, nil, nil)
}

// Remove removes a container and its anonymous volumes, stopping it first.
func (d *Docker) Remove(ctx context.Context, id string) error {
	return d.do(ctx, http.MethodDelete, "containers/"+id, url.Values{"force": {"1"}, "v": {"1"}}, nil, nil)
}

// RemoveVolume removes a named volume.
func (d *Docker) RemoveVolume(ctx context.Context, name string) error {
	return d.do(ctx, http.MethodDelete, "volumes/"+name, url.Values{"force": {"1"}}, nil, nil)
}

type inspectJSON struct {
	ID     string `json:"Id"`
	Name   string `json:"Name"`
	Image  string `json:"Image"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	State struct {
		Running bool `json:"Running"`
	} `json:"State"`
	HostConfig      HostConfig `json:"HostConfig"`
	NetworkSettings struct {
		Networks map[string]struct {
			IPAddress string `json:"IPAddress"`
		} `json:"Networks"`
	} `json:"NetworkSettings"`
}

// Inspect returns the state, labels, networks and security settings of a container.
func (d *Docker) Inspect(ctx context.Context, id string) (ContainerInfo, error) {
	var in inspectJSON
	if err := d.do(ctx, http.MethodGet, "containers/"+id+"/json", nil, nil, &in); err != nil {
		return ContainerInfo{}, err
	}
	info := ContainerInfo{ID: in.ID, Name: strings.TrimPrefix(in.Name, "/"), Image: in.Image,
		Labels: in.Config.Labels, Running: in.State.Running, Host: in.HostConfig}
	info.Networks = map[string]string{}
	for n, e := range in.NetworkSettings.Networks {
		info.Networks[n] = e.IPAddress
	}
	return info, nil
}

// List returns the running containers that carry every label of labels ("key=value").
func (d *Docker) List(ctx context.Context, labels ...string) ([]ContainerInfo, error) {
	filters, err := json.Marshal(map[string][]string{"label": labels})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrDocker, err)
	}
	var out []struct {
		ID     string            `json:"Id"`
		Names  []string          `json:"Names"`
		Image  string            `json:"Image"`
		Labels map[string]string `json:"Labels"`
		State  string            `json:"State"`
	}
	if err := d.do(ctx, http.MethodGet, "containers/json", url.Values{"filters": {string(filters)}}, nil,
		&out); err != nil {
		return nil, err
	}
	infos := make([]ContainerInfo, 0, len(out))
	for _, c := range out {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		infos = append(infos, ContainerInfo{ID: c.ID, Name: name, Image: c.Image, Labels: c.Labels,
			Running: c.State == "running"})
	}
	return infos, nil
}

// Exec runs command in a running container and returns its standard output; a non-zero exit code
// is an error that carries the standard error.
func (d *Docker) Exec(ctx context.Context, container string, command ...string) (string, error) {
	var created struct {
		ID string `json:"Id"`
	}
	req := map[string]any{"Cmd": command, "AttachStdout": true, "AttachStderr": true}
	if err := d.do(ctx, http.MethodPost, "containers/"+container+"/exec", nil, req, &created); err != nil {
		return "", err
	}
	resp, err := d.send(ctx, http.MethodPost, "exec/"+created.ID+"/start", nil,
		strings.NewReader(`{"Detach":false,"Tty":false}`))
	if err != nil {
		return "", err
	}
	stdout, stderr, err := demux(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return "", err
	}
	var state struct {
		ExitCode int `json:"ExitCode"`
	}
	if err := d.do(ctx, http.MethodGet, "exec/"+created.ID+"/json", nil, nil, &state); err != nil {
		return "", err
	}
	if state.ExitCode != 0 {
		return stdout, fmt.Errorf("%w: exec %s: exit %d: %s", ErrDocker, command[0], state.ExitCode,
			strings.TrimSpace(stderr))
	}
	return stdout, nil
}

// demux splits the multiplexed stream of an exec without a terminal: each frame is an 8-byte header
// (stream, 3 zero bytes, big-endian size) followed by the payload.
func demux(r io.Reader) (string, string, error) {
	var out, errOut strings.Builder
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(r, header); err != nil {
			if errors.Is(err, io.EOF) {
				return out.String(), errOut.String(), nil
			}
			return "", "", fmt.Errorf("%w: exec stream: %w", ErrDocker, err)
		}
		size := int64(binary.BigEndian.Uint32(header[4:]))
		dst := &out
		if header[0] == 2 {
			dst = &errOut
		}
		if _, err := io.CopyN(dst, r, size); err != nil {
			return "", "", fmt.Errorf("%w: exec stream: %w", ErrDocker, err)
		}
	}
}
