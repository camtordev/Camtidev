package simulators_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/simulators"
	"github.com/camtordev/bunji/internal/simulators/otp"
	"github.com/camtordev/bunji/internal/simulators/sms"
)

// call sends a plain HTTP request to the proxy with the Host of the real service, as the DNS redirect makes the
// application do.
func call(t *testing.T, m *simulators.Manager, method, host, path, ctype, body string) (int, string) {
	t.Helper()
	addr, _ := m.ProxyAddrs()
	req, err := http.NewRequest(method, "http://"+addr+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	if ctype != "" {
		req.Header.Set("Content-Type", ctype)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

const form = "application/x-www-form-urlencoded"

func TestSIM02_FixedGoogleURLsGoToTheOIDCSimulatorWithBanner(t *testing.T) {
	var seen []string
	oidc := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Method+" "+r.URL.Path)
		if strings.HasSuffix(r.URL.Path, "/authorize") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, `<html><body class="x"><h1>Login</h1></body></html>`)
			return
		}
		_, _ = io.WriteString(w, `{"email":"usuario.prueba@example.test"}`)
	}))
	defer oidc.Close()
	m, _, _ := startWith(t, func(o *simulators.Options) { o.Components = map[string]string{"oidc": oidc.URL} })

	code, page := call(t, m, "GET", "accounts.google.com", "/o/oauth2/v2/auth?client_id=x", "", "")
	if code != 200 || !strings.Contains(page, "SIMULACIÓN") || !strings.Contains(page, "<h1>Login</h1>") {
		t.Fatalf("authorize: %d %s", code, page)
	}
	code, info := call(t, m, "GET", "openidconnect.googleapis.com", "/v1/userinfo", "", "")
	if code != 200 || !strings.Contains(info, "usuario.prueba@example.test") {
		t.Fatalf("userinfo: %d %s", code, info)
	}
	if len(seen) != 2 || seen[0] != "GET /default/authorize" || seen[1] != "GET /default/userinfo" {
		t.Fatalf("component saw %v", seen)
	}
	if l := m.Log(); l[0].Simulator != "google" || l[1].Host != "openidconnect.googleapis.com" {
		t.Fatalf("log = %+v", l)
	}
}

// CA-SIM-02.2: an application may ask the provider for plain OAuth, without the openid scope (storybooks) or the
// response type (GitHub needs none); the simulator, which only speaks OpenID Connect, answered 400.
func TestSIM02_PlainOAuthRequestIsCompleted(t *testing.T) {
	var scopes, types []string
	oidc := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		scopes = append(scopes, r.URL.Query().Get("scope"))
		types = append(types, r.URL.Query().Get("response_type"))
	}))
	defer oidc.Close()
	m, _, _ := startWith(t, func(o *simulators.Options) { o.Components = map[string]string{"oidc": oidc.URL} })

	call(t, m, "GET", "accounts.google.com", "/o/oauth2/v2/auth?scope=profile&response_type=code", "", "")
	call(t, m, "GET", "github.com", "/login/oauth/authorize?scope=user:email", "", "")
	call(t, m, "GET", "accounts.google.com", "/o/oauth2/v2/auth?scope=openid%20email&response_type=code", "", "")

	if got := strings.Join(scopes, "|"); got != "openid profile|openid user:email|openid email" {
		t.Fatalf("scopes %q", got)
	}
	if got := strings.Join(types, "|"); got != "code|code|code" {
		t.Fatalf("response types %q", got)
	}
}

func TestSIM02_ComponentDownIsAControlled502(t *testing.T) {
	m, _, _ := start(t)
	if code, _ := call(t, m, "GET", "github.com", "/login/oauth/authorize", "", ""); code != 502 {
		t.Fatalf("status %d", code)
	}
}

func TestSIM04_1_SMSIsCapturedAndItsCodeRead(t *testing.T) {
	m, _, _ := start(t)
	body := url.Values{"To": {"+59170000000"}, "Body": {"Your code is 734921"}}.Encode()
	code, resp := call(t, m, "POST", "api.twilio.com", "/2010-04-01/Accounts/AC1/Messages.json", form, body)
	if code != 201 || !strings.Contains(resp, `"status":"queued"`) {
		t.Fatalf("send: %d %s", code, resp)
	}
	msg, err := sms.Last(m.Captures(), "+59170000000")
	if err != nil || msg.Code != "734921" {
		t.Fatalf("msg = %+v %v", msg, err)
	}
	if _, err := sms.Last(m.Captures(), "+1"); err == nil {
		t.Fatal("other number must have no message")
	}
}

func TestSIM04_2_TOTPFollowsRFC6238(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // "12345678901234567890"
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924"} {
		got, err := otp.Code(secret, time.Unix(at, 0))
		if err != nil || got != want {
			t.Errorf("t=%d: %s %v, want %s", at, got, err, want)
		}
	}
	if _, err := otp.Code("not base32!", time.Now()); err == nil {
		t.Error("bad secret must fail")
	}
}

func TestSIM05_1_MapsAnswerWithValidShape(t *testing.T) {
	m, _, _ := start(t)
	code, body := call(t, m, "GET", "maps.googleapis.com", "/maps/api/geocode/json?address=x", "", "")
	if code != 200 || !strings.Contains(body, `"status":"OK"`) || !strings.Contains(body, `"lat"`) {
		t.Fatalf("%d %s", code, body)
	}
}

func TestSIM05_2_TwoCardsOneApprovedOneDeclined(t *testing.T) {
	m, _, _ := start(t)
	ok, body := call(t, m, "POST", "api.stripe.com", "/v1/charges", form, "amount=1000&card[number]=4242424242424242")
	if ok != 200 || !strings.Contains(body, "ch_sim_1") || !strings.Contains(body, `"amount":1000`) {
		t.Fatalf("approved: %d %s", ok, body)
	}
	no, body := call(t, m, "POST", "api.stripe.com", "/v1/charges", form, "amount=1000&card[number]=4000000000000002")
	if no != 402 || !strings.Contains(body, "card_declined") {
		t.Fatalf("declined: %d %s", no, body)
	}
	ok, body = call(t, m, "POST", "api.stripe.com", "/v1/charges", "application/json",
		`{"source":"tok_chargeDeclined"}`)
	if ok != 402 {
		t.Fatalf("token declined: %d %s", ok, body)
	}
}

func TestSIM05_3_UnknownHostIsRecordedAsUnavailable(t *testing.T) {
	m, _, _ := start(t)
	call(t, m, "GET", "api.sendgrid.test", "/v3/mail/send", "", "")
	call(t, m, "GET", "api.sendgrid.test", "/v3/other", "", "")
	call(t, m, "GET", "api.other.test", "/", "", "")
	got := m.Unavailable()
	if len(got) != 2 || got[0] != "api.other.test" || got[1] != "api.sendgrid.test" {
		t.Fatalf("unavailable = %v", got)
	}
}

func TestSIM05_4_S3VirtualHostBecomesPathStyleOnTheLocalStore(t *testing.T) {
	var got []string
	s3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got = append(got, r.Method+" "+r.URL.Path+" "+string(b))
		_, _ = io.WriteString(w, "stored")
	}))
	defer s3.Close()
	m, _, _ := startWith(t, func(o *simulators.Options) { o.Components = map[string]string{"s3": s3.URL} })
	call(t, m, "PUT", "mybucket.s3.amazonaws.com", "/dir/a.txt", "text/plain", "hello")
	call(t, m, "GET", "s3.amazonaws.com", "/mybucket/dir/a.txt", "", "")
	if len(got) != 2 || got[0] != "PUT /mybucket/dir/a.txt hello" || got[1] != "GET /mybucket/dir/a.txt " {
		t.Fatalf("store saw %q", got)
	}
}

func TestSIM05_QRPaymentIsNotifiedByWebhook(t *testing.T) {
	notified := make(chan string, 1)
	app := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		notified <- string(b)
	}))
	defer app.Close()
	m, _, _ := start(t)
	body := url.Values{"amount": {"15.50"}, "callback_url": {app.URL + "/hooks/qr"}}.Encode()
	code, resp := call(t, m, "POST", "api.qr-bank.example", "/qr/generate", form, body)
	if code != 201 || !strings.Contains(resp, "qr_sim_1") {
		t.Fatalf("generate: %d %s", code, resp)
	}
	select {
	case got := <-notified:
		if !strings.Contains(got, `"status":"paid"`) || !strings.Contains(got, "15.50") {
			t.Fatalf("webhook body %s", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no webhook")
	}
	if code, st := call(t, m, "GET", "api.qr-bank.example", "/qr/qr_sim_1/status", "", ""); code != 200 ||
		!strings.Contains(st, "paid") {
		t.Fatalf("status: %d %s", code, st)
	}
}

func TestWebhookToAnExternalAddressIsNotCalled(t *testing.T) {
	m, _, _ := start(t)
	body := url.Values{"amount": {"1"}, "callback_url": {"http://203.0.113.9/steal"}}.Encode()
	if code, _ := call(t, m, "POST", "api.qr-bank.example", "/qr/generate", form, body); code != 201 {
		t.Fatalf("status %d", code)
	}
	_ = m.Stop(context.Background()) // would block if a call were in flight
}
