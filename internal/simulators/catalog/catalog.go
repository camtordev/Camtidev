// Package catalog loads the simulators of external services and finds the one that answers a host.
package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// When restricts a route to the requests whose parameter has a given value. The parameter is looked up in the query,
// the form and the JSON body, in that order. Exactly one of Equals, Prefix and Contains is set.
type When struct {
	Param    string `yaml:"param"`
	Equals   string `yaml:"equals"`
	Prefix   string `yaml:"prefix"`
	Contains string `yaml:"contains"`
}

// Forward sends the request to a component of the sandbox (for example the OIDC simulator) instead of answering.
type Forward struct {
	// To is the name of the component, resolved by the manager to a base URL.
	To string `yaml:"to"`
	// Path replaces the path of the request when set.
	Path string `yaml:"path"`
	// PathStyleBucket moves the bucket of a virtual-host S3 address (bucket.s3.amazonaws.com) into the path.
	PathStyleBucket bool `yaml:"path_style_bucket"`
	// Banner is a notice added to the HTML pages of the component; it says the screen is a simulation.
	Banner string `yaml:"banner"`
}

// Webhook calls the application back after the route answers (for example a bank notifying a payment).
type Webhook struct {
	// URL is a template; it normally takes the address from a parameter of the request.
	URL         string `yaml:"url"`
	ContentType string `yaml:"content_type"`
	Body        string `yaml:"body"`
}

// Route answers a method and path. A path segment "*" matches any one segment. The first route that matches wins, so
// scenarios (When) go before the default route.
type Route struct {
	Method  string            `yaml:"method"`
	Path    string            `yaml:"path"`
	When    *When             `yaml:"when"`
	Status  int               `yaml:"status"`
	Headers map[string]string `yaml:"headers"`
	// Body is a text/template over the request (see Request).
	Body string `yaml:"body"`
	// Capture keeps the request so the exploration can read it (an SMS, for example).
	Capture bool     `yaml:"capture"`
	Forward *Forward `yaml:"forward"`
	Webhook *Webhook `yaml:"webhook"`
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
		if err := r.validate(); err != nil {
			return nil, fmt.Errorf("route %d: %w", i, err)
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

// ForHost returns the simulator of host (case insensitive, port ignored), or nil. A host pattern "*.example.com"
// matches any subdomain.
func (c *Catalog) ForHost(host string) *Simulator {
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.Contains(host[i:], "]") {
		host = host[:i]
	}
	host = strings.ToLower(host)
	if s, ok := c.byHost[host]; ok {
		return s
	}
	for rest := host; ; {
		_, after, found := strings.Cut(rest, ".")
		if !found {
			return nil
		}
		if s, ok := c.byHost["*."+after]; ok {
			return s
		}
		rest = after
	}
}

// All returns the simulators in file order.
func (c *Catalog) All() []*Simulator { return c.all }
