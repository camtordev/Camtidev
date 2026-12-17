package pack

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/replica"
	"github.com/camtordev/bunji/internal/simulators/catalog"
	"github.com/camtordev/bunji/simulators"
)

// oauthUpstream is the login simulator the replica serves when the system runs one (HU-REP-09).
func oauthUpstream(services map[string]any) string {
	if _, ok := services[sandbox.OIDCService]; !ok {
		return ""
	}
	return "http://" + sandbox.OIDCService + ":" + strconv.Itoa(sandbox.OIDCPort)
}

// OAuthFile returns oauth.json: the login providers of the simulator catalog whose routes go to the
// login simulator, with their real hosts and the path of each route in the simulator.
func OAuthFile() ([]byte, error) {
	cat, err := catalog.Load(simulators.FS)
	if err != nil {
		return nil, fmt.Errorf("pack: simulator catalog: %w", err)
	}
	var out []replica.OAuthProvider
	for _, sim := range cat.All() {
		p := replica.OAuthProvider{ID: sim.ID, Hosts: slices.Clone(sim.Hosts)}
		for _, r := range sim.Routes {
			if r.Forward != nil && r.Forward.To == sandbox.OIDCService {
				p.Routes = append(p.Routes, replica.OAuthRoute{Method: r.Method, Path: r.Path, To: r.Forward.Path})
			}
		}
		if len(p.Routes) > 0 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b replica.OAuthProvider) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("pack: encode %s: %w", replica.OAuthFileName, err)
	}
	return append(data, '\n'), nil
}
