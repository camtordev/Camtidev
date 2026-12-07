// Package catalog loads the simulators of external services and finds the one that answers a host.
package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Route is a static response to a method and path.
type Route struct {
	Method  string            `yaml:"method"`
	Path    string            `yaml:"path"`
	Status  int               `yaml:"status"`
	Headers map[string]string `yaml:"headers"`
	Body    string            `yaml:"body"`
}

// Simulator replaces one external service.
type Simulator struct {
	ID          string   `yaml:"id"`
	Version     int      `yaml:"version"`
	Description string   `yaml:"description"`
	Hosts       []string `yaml:"hosts"`
	Routes      []Route  `yaml:"routes"`
}

// Catalog is a set of simulators indexed by host.
type Catalog struct {
	byHost map[string]*Simulator
	all    []*Simulator
}

// Load reads every *.yaml of fsys. A file with unknown fields, a missing field or a host claimed twice is an error.
func Load(fsys fs.FS) (*Catalog, error) {
	names, err := fs.Glob(fsys, "*.yaml")
	if err != nil {
		return nil, fmt.Errorf("catalog: list: %w", err)
	}
	sort.Strings(names)
	c := &Catalog{byHost: map[string]*Simulator{}}
	for _, name := range names {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("catalog: read %s: %w", name, err)
		}
		s, err := parse(data)
		if err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", name, err)
		}
		if err := c.add(s); err != nil {
			return nil, fmt.Errorf("catalog: %s: %w", name, err)
		}
	}
	return c, nil
}

func parse(data []byte) (*Simulator, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var s Simulator
	if err := dec.Decode(&s); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decode: %w", err)
	}
	if s.ID == "" || s.Version < 1 || len(s.Hosts) == 0 {
		return nil, errors.New("id, version and hosts are required")
	}
	for i, r := range s.Routes {
		if r.Method == "" || !strings.HasPrefix(r.Path, "/") || r.Status < 100 || r.Status > 599 {
			return nil, fmt.Errorf("route %d: method, a path starting with / and a valid status are required", i)
		}
	}
	return &s, nil
}

func (c *Catalog) add(s *Simulator) error {
	for _, h := range s.Hosts {
		h = strings.ToLower(h)
		if other, dup := c.byHost[h]; dup {
			return fmt.Errorf("host %s is already claimed by %s", h, other.ID)
		}
		c.byHost[h] = s
	}
	c.all = append(c.all, s)
	return nil
}

// ForHost returns the simulator of host (case insensitive, port ignored), or nil.
func (c *Catalog) ForHost(host string) *Simulator {
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	return c.byHost[strings.ToLower(host)]
}

// All returns the simulators in file order.
func (c *Catalog) All() []*Simulator { return c.all }

// Match returns the route of s for the request, or nil.
func (s *Simulator) Match(method, path string) *Route {
	for i := range s.Routes {
		if s.Routes[i].Method == method && s.Routes[i].Path == path {
			return &s.Routes[i]
		}
	}
	return nil
}

// Respond writes the route as an HTTP response.
func (r *Route) Respond(w http.ResponseWriter) {
	for k, v := range r.Headers {
		w.Header().Set(k, v)
	}
	w.WriteHeader(r.Status)
	_, _ = io.WriteString(w, r.Body)
}
