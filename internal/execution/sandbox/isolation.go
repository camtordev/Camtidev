package sandbox

import (
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"

	"github.com/camtordev/bunji/internal/execution/recipe"
)

// Networks of an isolated sandbox: sandbox has no way out; edge has one and only the entry point and the
// simulators container belong to it.
const (
	NetworkSandbox = "sandbox"
	NetworkEdge    = "edge"
	// SimulatorsName is the service that stands in for everything external.
	SimulatorsName = "simulators"
)

// ErrNoEntry is returned when an isolated recipe has no gateway to be the entry point.
var ErrNoEntry = errors.New("sandbox: an isolated sandbox needs a gateway as its entry point")

// Limits bound each container (CA-EJE-09.2). A zero value leaves that resource unlimited.
type Limits struct {
	MemoryMB int
	CPUs     float64
	PIDs     int
}

// SimulatorsService is the container of the simulators: the DNS and the proxy of HU-SIM-01. It is the only service
// on both networks, and by default it forwards nothing to the internet, it only simulates.
type SimulatorsService struct {
	Image   string
	Command []string
	Env     map[string]string
	Volumes []string
}

// Isolation says how the sandbox is closed.
type Isolation struct {
	Limits Limits
	// Simulators, when set, runs on both networks and is the DNS of every other service.
	Simulators *SimulatorsService
	// TrustDir is the host folder with what the components need to trust the authority of the simulators: ca.pem and
	// the PHP ini (HU-SIM-01). Empty leaves the components as they are.
	TrustDir string
	// Shift moves the closed network to the next addresses, once for each time that another sandbox had them.
	Shift int
}

// WithEntryGateway returns rc with a gateway in front of the web component when it has none, so the application
// itself never needs a route out to publish its port. Health checks then go through the gateway.
func WithEntryGateway(rc recipe.Recipe) recipe.Recipe {
	if rc.Gateway != nil || rc.Method != recipe.MethodRailpack || len(rc.Components) == 0 {
		return rc
	}
	web := rc.WebName()
	rc.Gateway = &recipe.Gateway{Image: GatewayImage, Port: GatewayPort, Default: web}
	rc.Health.Component = recipe.GatewayName
	return rc
}

// subnets is how many closed networks fit in the addresses of Bunji.
const subnets = 250

// subnetOf gives each project its own /24 so two sandboxes at once hardly ever collide; Up moves the one that does.
// Docker hands out the addresses of the other services from ipRange, the upper half, so the fixed address of the
// simulators, in the lower half, is never taken first: before, a database that started earlier could get .2 and the
// simulators failed with "Address already in use".
func subnetOf(project string, shift int) (subnet, simulatorsIP, ipRange string) {
	h := fnv.New32a()
	_, _ = h.Write([]byte(project))
	third := strconv.Itoa((int(h.Sum32()%subnets) + shift) % subnets)
	return "10.77." + third + ".0/24", "10.77." + third + ".2", "10.77." + third + ".128/25"
}

// SimulatorsAddress is the address of the simulators on the closed network of a project, after shift moves.
func SimulatorsAddress(project string, shift int) string {
	_, ip, _ := subnetOf(project, shift)
	return ip
}

func isolate(cf *composeFile, project, runID string, iso *Isolation) error {
	entry, ok := cf.Services[recipe.GatewayName]
	if !ok {
		return ErrNoEntry
	}
	published := entry.Ports
	labels := map[string]string{RunLabel: runID}
	subnet, simIP, ipRange := subnetOf(project, iso.Shift)
	cf.Networks = map[string]composeNetwork{
		NetworkSandbox: {Internal: true, Labels: labels},
		NetworkEdge:    {Labels: labels},
	}
	if iso.Simulators != nil {
		n := cf.Networks[NetworkSandbox]
		n.IPAM = &ipam{Config: []map[string]string{{"subnet": subnet, "ip_range": ipRange}}}
		cf.Networks[NetworkSandbox] = n
	}
	for name, svc := range cf.Services {
		svc.Networks = map[string]*serviceNetwork{NetworkSandbox: nil}
		svc.Ports = nil
		if iso.Simulators != nil {
			svc.DNS = []string{simIP}
		}
		applyLimits(&svc, iso.Limits)
		cf.Services[name] = svc
	}
	// The gateway is the entry point: it publishes the port on the loopback and so needs the network with a way out.
	gw := cf.Services[recipe.GatewayName]
	gw.Networks[NetworkEdge] = nil
	gw.Ports = published
	cf.Services[recipe.GatewayName] = gw
	if iso.Simulators != nil {
		cf.Services[SimulatorsName] = simulatorsService(iso, labels, simIP)
	}
	return nil
}

// SimulatorsIPEnv is the variable that tells the simulators container its own address on the sandbox network.
const SimulatorsIPEnv = "BUNJI_SIM_PROXY_IP"

func applyLimits(svc *composeService, l Limits) {
	if l.MemoryMB > 0 {
		svc.MemLimit = fmt.Sprintf("%dm", l.MemoryMB)
	}
	svc.CPUs = l.CPUs
	svc.PidsLimit = l.PIDs
}

func simulatorsService(iso *Isolation, labels map[string]string, ip string) composeService {
	s := iso.Simulators
	env := escape(s.Env)
	if env == nil {
		env = map[string]string{}
	}
	env[SimulatorsIPEnv] = ip
	svc := composeService{Image: s.Image, Environment: env, Labels: labels, Volumes: s.Volumes,
		Networks: map[string]*serviceNetwork{NetworkSandbox: {IPv4: ip}, NetworkEdge: nil}}
	if len(s.Command) > 0 {
		svc.Command = s.Command
	}
	applyLimits(&svc, iso.Limits)
	return svc
}
