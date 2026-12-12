package simulators_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mdns "github.com/miekg/dns"

	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/simulators/ca"
	"github.com/camtordev/bunji/internal/simulators/catalog"
	"github.com/camtordev/bunji/internal/simulators/proxy"
	bunjisims "github.com/camtordev/bunji/simulators"
)

func fixedNow() time.Time { return time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC) }

func start(t *testing.T) (*simulators.Manager, simulators.Network, string) {
	t.Helper()
	return startWith(t, nil)
}

func startWith(t *testing.T, tweak func(*simulators.Options)) (*simulators.Manager, simulators.Network, string) {
	t.Helper()
	cat, err := catalog.Load(bunjisims.FS)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	opts := simulators.Options{Dir: dir, Catalog: cat, ProxyIP: net.ParseIP("127.0.0.1"),
		DNSAddr: "127.0.0.1:0", HTTPAddr: "127.0.0.1:0", HTTPSAddr: "127.0.0.1:0", Now: fixedNow}
	if tweak != nil {
		tweak(&opts)
	}
	m, err := simulators.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	netw, err := m.Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Stop(context.Background()) })
	return m, netw, dir
}

// httpsClient dials the proxy whatever the host is, trusting only the project's authority.
func httpsClient(t *testing.T, m *simulators.Manager, netw simulators.Network) *http.Client {
	t.Helper()
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(netw.CAPEM) {
		t.Fatal("bad CA pem")
	}
	_, httpsAddr := m.ProxyAddrs()
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12, Time: fixedNow},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, httpsAddr)
		}}}
}

func TestSIM01_1_ExternalHostResolvesToProxy(t *testing.T) {
	_, netw, _ := start(t)
	q := new(mdns.Msg).SetQuestion("api.stripe.com.", mdns.TypeA)
	r, _, err := new(mdns.Client).Exchange(q, netw.DNS)
	if err != nil || len(r.Answer) != 1 || r.Answer[0].(*mdns.A).A.String() != "127.0.0.1" {
		t.Fatalf("answer = %v err = %v", r, err)
	}
	q = new(mdns.Msg).SetQuestion("db.", mdns.TypeA) // internal, no upstream configured
	if r, _, err = new(mdns.Client).Exchange(q, netw.DNS); err != nil || r.Rcode != mdns.RcodeNameError {
		t.Fatalf("internal name without upstream: %v %v", r, err)
	}
}

func TestSIM01_2_HTTPSAnsweredBySimulatorWithTrustedCA(t *testing.T) {
	m, netw, _ := start(t)
	c := httpsClient(t, m, netw)
	resp, err := c.Post("https://api.stripe.com/v1/charges", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("a client trusting the CA must connect: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(body), "ch_sim_1") {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
	plain := &http.Client{Transport: c.Transport.(*http.Transport).Clone()}
	plain.Transport.(*http.Transport).TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, Time: fixedNow}
	if _, err := plain.Get("https://api.stripe.com/v1/charges"); err == nil {
		t.Fatal("a client that does not trust the CA must fail")
	}
}

func TestSIM01_3_UnknownHostGets502AndLog(t *testing.T) {
	m, netw, dir := start(t)
	resp, err := httpsClient(t, m, netw).Get("https://unknown.example.org/x?y=1")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != 502 || body["source"] != "bunji-simulators" {
		t.Fatalf("status %d body %v", resp.StatusCode, body)
	}
	log := m.Log()
	want := proxy.Entry{Host: "unknown.example.org", Method: "GET", Path: "/x", Simulator: proxy.NoSimulator,
		Time: "2026-01-02T03:04:05Z"}
	if len(log) != 1 || log[0] != want {
		t.Fatalf("log = %+v", log)
	}
	data, err := os.ReadFile(filepath.Join(dir, simulators.LogFile))
	if err != nil || !strings.Contains(string(data), `"simulator":"sin simulador"`) {
		t.Fatalf("log file: %q %v", data, err)
	}
}

func TestSIM01_4_AuthorityStaysInWorkspaceWith0600(t *testing.T) {
	_, netw, dir := start(t)
	for _, f := range []string{ca.CertFile, ca.KeyFile} {
		st, err := os.Stat(filepath.Join(dir, "ca", f))
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("%s: %v %v", f, st, err)
		}
	}
	if netw.CADir != filepath.Join(dir, "ca") {
		t.Fatalf("CADir = %s", netw.CADir)
	}
}

func TestPlainHTTPUsesHostHeader(t *testing.T) {
	m, _, _ := start(t)
	httpAddr, _ := m.ProxyAddrs()
	req, _ := http.NewRequest("GET", "http://"+httpAddr+"/maps/api/geocode/json", nil)
	req.Host = "maps.googleapis.com"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 || m.Log()[0].Simulator != "maps" {
		t.Fatalf("status %d log %+v", resp.StatusCode, m.Log())
	}
}

func TestSIM01_CAReloadedAndTrust(t *testing.T) {
	dir := t.TempDir()
	a, err := ca.Generate(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ca.Load(dir, nil)
	if err != nil || string(a.CertPEM()) != string(b.CertPEM()) {
		t.Fatalf("reload: %v", err)
	}
	if tr := ca.TrustFor("node"); tr.Env["NODE_EXTRA_CA_CERTS"] != ca.ContainerCAPath {
		t.Fatal("node trust")
	}
	if tr := ca.TrustFor("java"); !strings.Contains(tr.PreStart, "keytool") {
		t.Fatal("java trust")
	}
	if tr := ca.TrustFor("php"); !strings.Contains(string(tr.Files[ca.PHPIniPath]), "openssl.cafile") {
		t.Fatal("php trust")
	}
	if ca.TrustFor("python").Env["REQUESTS_CA_BUNDLE"] == "" {
		t.Fatal("python trust")
	}
}
