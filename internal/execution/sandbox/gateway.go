package sandbox

import (
	"errors"
	"fmt"
	"strings"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// CaddyfileName is the file of the gateway configuration, in the work directory.
const CaddyfileName = "Caddyfile"

// ErrGateway reports a gateway that refers to a component the recipe does not have.
var ErrGateway = errors.New("sandbox: invalid gateway")

// Caddyfile returns the configuration of the gateway: each route sends its prefix to the component, and
// everything else goes to the default component. The browser sees one origin, so the frontend needs no CORS
// (RP-03, HU-EJE-08). It is also the proxy of the browser of the exploration (D-18), which asks it for a tunnel to each
// site outside. There is none, and the gateway says so: the application would spend its time in refusing them.
func Caddyfile(g recipe.Gateway, components []recipe.Component) ([]byte, error) {
	upstream := func(name string) (string, error) {
		for _, c := range components {
			if c.Name == name {
				return fmt.Sprintf("%s:%d", c.Name, c.Port), nil
			}
		}
		return "", fmt.Errorf("%w: component %q not in the recipe", ErrGateway, name)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "{\n\tadmin off\n\tauto_https off\n}\n\n:%d {\n", g.Port)
	b.WriteString("\t@tunnel method CONNECT\n\thandle @tunnel {\n\t\trespond 502\n\t}\n")
	for i, r := range g.Routes {
		to, err := upstream(r.Component)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "\t@route%d path %s %s/*\n\thandle @route%d {\n\t\treverse_proxy %s\n\t}\n",
			i, r.Prefix, strings.TrimSuffix(r.Prefix, "/"), i, to)
	}
	to, err := upstream(g.Default)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "\thandle {\n\t\treverse_proxy %s\n\t}\n}\n", to)
	return []byte(b.String()), nil
}

// gatewayService returns the compose service of the gateway.
func gatewayService(g recipe.Gateway, components []recipe.Component, labels map[string]string) composeService {
	deps := map[string]dependency{}
	for _, c := range components {
		deps[c.Name] = dependency{Condition: "service_started"}
	}
	return composeService{Image: g.Image, Labels: labels, Ports: []string{localhostPort(g.Port)},
		Volumes: []string{"./" + CaddyfileName + ":/etc/caddy/Caddyfile:ro"}, DependsOn: deps}
}
