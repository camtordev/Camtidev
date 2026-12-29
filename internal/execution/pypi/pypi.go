package pypi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// indexURL is the index of Python.
const indexURL = "https://pypi.org"

const (
	// requestTimeout is for each request.
	requestTimeout = 20 * time.Second
	// maxDocument and maxWheel are more than the answers and the packages that matter here.
	maxDocument = 16 << 20
	maxWheel    = 24 << 20
)

// errUnknown reports a package or a version that the index does not have.
var errUnknown = errors.New("pypi: not in the index")

// Client asks the index.
type Client struct {
	http *http.Client
	base string
}

// New returns a Client. base is the address of the index; empty means the one of Python.
func New(base string) *Client {
	if base == "" {
		base = indexURL
	}
	return &Client{http: &http.Client{Timeout: requestTimeout}, base: base}
}

// release is one version of a package.
type release struct {
	Info struct {
		RequiresPython string `json:"requires_python"`
	} `json:"info"`
	Files []published `json:"urls"`
}

// published is one file of a release.
type published struct {
	Name string `json:"filename"`
	Kind string `json:"packagetype"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
	// RequiresPython and Yanked are only in the list of all the versions.
	RequiresPython string `json:"requires_python"`
	Yanked         bool   `json:"yanked"`
}

// release returns a version of a package, or the last one when version is empty.
func (c *Client) release(ctx context.Context, name, version string) (release, error) {
	address := c.base + "/pypi/" + url.PathEscape(name)
	if version != "" {
		address += "/" + url.PathEscape(version)
	}
	data, err := c.get(ctx, address+"/json", maxDocument)
	if err != nil {
		return release{}, err
	}
	var r release
	if err := json.Unmarshal(data, &r); err != nil {
		return release{}, fmt.Errorf("pypi: read %s: %w", name, err)
	}
	return r, nil
}

func (c *Client) get(ctx context.Context, address string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, fmt.Errorf("pypi: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("pypi: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, errUnknown
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("pypi: %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("pypi: %w", err)
	}
	return data, nil
}

// normal is the form of a name that the index compares.
func normal(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "-", ".", "-").Replace(name))
}
