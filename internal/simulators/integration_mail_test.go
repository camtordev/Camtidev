//go:build integration

package simulators_test

import (
	"context"
	"net"
	"net/smtp"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/camtordev/bunji/internal/execution/sandbox"
	"github.com/camtordev/bunji/internal/simulators/mail"
)

// startMailpit runs the pinned catcher image and returns its SMTP and API addresses on the loopback.
func startMailpit(t *testing.T) (smtpAddr, apiAddr string) {
	t.Helper()
	image := sandbox.MailCatcher().Image
	out, err := exec.Command("docker", "run", "-d", "--rm", "--label", "bunji.run=test-mailpit",
		"-p", "127.0.0.1::1025", "-p", "127.0.0.1::8025", image).CombinedOutput()
	if err != nil {
		t.Fatalf("docker run: %v: %s", err, out)
	}
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "-f", id).Run() })
	port := func(p string) string {
		o, err := exec.Command("docker", "port", id, p).Output()
		if err != nil {
			t.Fatalf("docker port: %v", err)
		}
		return strings.TrimSpace(strings.Split(string(o), "\n")[0])
	}
	return strings.Replace(port("1025/tcp"), "0.0.0.0", "127.0.0.1", 1),
		strings.Replace(port("8025/tcp"), "0.0.0.0", "127.0.0.1", 1)
}

// T-SIM-03.1 and T-SIM-03.2 at the level of the catcher: a message sent over SMTP is captured and its recovery
// link and code are read by the API. The F-LAR flow (password recovery) runs on the dev's machine with the full stack.
func TestSIM03_MessageIsCapturedAndReadByAPI(t *testing.T) {
	smtpAddr, apiAddr := startMailpit(t)
	client := mail.New("http://"+apiAddr, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	for i := 0; i < 60; i++ {
		if c, err := net.DialTimeout("tcp", smtpAddr, time.Second); err == nil {
			_ = c.Close()
			break
		}
		time.Sleep(time.Second)
	}
	body := "Subject: Reset your password\r\n\r\nGo to https://app.test/reset?token=zzz code 123456\r\n"
	if err := smtp.SendMail(smtpAddr, nil, "app@app.test", []string{"ana@example.test"}, []byte(body)); err != nil {
		t.Fatal(err)
	}
	m, err := client.Latest(ctx, "reset")
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Links) != 1 || m.Links[0] != "https://app.test/reset?token=zzz" || m.Codes[0] != "123456" {
		t.Fatalf("message = %+v", m)
	}
}
