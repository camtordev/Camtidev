package explore

import (
	"net"
	"net/url"
	"slices"
	"strings"
)

// The sandbox has no Internet (HU-EJE-09), so every request of a page to a public host fails: a CDN asset, a font,
// an analytics script. Those failures say nothing about the system, so they are recorded apart, as external
// resources not available, and do not mark the screen "with errors" (D-17, reading of CA-EXP-05.1).

// generatedHost is the domain of the addresses that the generated data has (HU-DAT-03). Nothing answers there: with its
// images counted as failures of the system, the home page of tech-blog was hidden.
const generatedHost = "example.test"

// isExternal reports whether a request goes to the public Internet: a public IP, or a host name with a dot that is
// not a local name. The services of the sandbox are reached by name without a dot (app, api) or by a private IP,
// and their failures stay errors of the system.
func isExternal(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	if ip := net.ParseIP(h); ip != nil {
		return !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsUnspecified()
	}
	if h == generatedHost || strings.HasSuffix(h, "."+generatedHost) {
		return true // the images and links of the generated data, which lead nowhere
	}
	for _, local := range []string{".local", ".localhost", ".internal", ".test"} {
		if strings.HasSuffix(h, local) {
			return false
		}
	}
	return strings.Contains(h, ".")
}

// failedRequest reports a request that did not complete, or a resource that answered 5xx.
func failedRequest(r Request) bool {
	return r.Failed || (r.Status >= 500 && r.Type != "Document")
}

// externalScriptFailed reports whether a script of a public host failed: then the uncaught JavaScript errors of the
// page are taken as its consequence ("moment is not defined" when moment.js comes from a CDN).
func (p Page) externalScriptFailed() bool {
	return slices.ContainsFunc(p.Requests, func(r Request) bool {
		return failedRequest(r) && r.Type == "Script" && isExternal(r.URL)
	})
}

// externalHosts returns, sorted, the public hosts whose requests failed on the page.
func (p Page) externalHosts() []string {
	var hosts []string
	for _, r := range p.Requests {
		if !failedRequest(r) || !isExternal(r.URL) {
			continue
		}
		if u, err := url.Parse(r.URL); err == nil && !slices.Contains(hosts, u.Hostname()) {
			hosts = append(hosts, u.Hostname())
		}
	}
	slices.Sort(hosts)
	return hosts
}
