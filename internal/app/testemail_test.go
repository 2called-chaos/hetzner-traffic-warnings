package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

func TestTestEmailSendsOneMessage(t *testing.T) {
	h := newHarness(t)
	h.env[app.EnvConfig] = smtpConfig

	r := h.run("test-email")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if len(h.notifier.sent) != 1 || h.notifier.sent[0].subject != "[traffic] test email from hetzner-traffic-warnings" {
		t.Fatalf("sent %+v", h.notifier.sent)
	}
	if !strings.Contains(h.notifier.sent[0].body, "Sent at:   2026-12-03 15:40:00 CET") {
		t.Errorf("body:\n%s", h.notifier.sent[0].body)
	}
	if r.stdout != "sent a test email to ops@example.com, oncall@example.com via mail.example:587\n" {
		t.Errorf("stdout %q", r.stdout)
	}
	if len(h.robot.calls) != 0 {
		t.Errorf("test-email needs no Robot, got %v", h.robot.calls)
	}
}

// A local Postfix: port 25, no TLS, no login.
func TestTestEmailOverLocalSMTPWithoutLogin(t *testing.T) {
	srv := newFakeSMTP(t)
	h := newHarness(t)
	h.notifier = nil
	h.env[app.EnvConfig] = fmt.Sprintf(`
[smtp]
host = "127.0.0.1"
port = %d
tls  = "none"
from = "root@server.example"
to   = ["ops@example.com"]
`, srv.port)

	r := h.run("test-email")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	mails := srv.received()
	if len(mails) != 1 || mails[0].auth != "" || mails[0].from != "root@server.example" {
		t.Errorf("want one email sent without login, got %+v", mails)
	}
}

func TestTestEmailErrors(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		code   int
		want   string
	}{
		"no config":   {"", 2, "test-email needs a config"},
		"no [smtp]":   {"[[address]]\naddress = \"192.0.2.11\"", 1, "no [smtp] table"},
		"send failed": {smtpConfig, 1, "sending test email: 550 relay denied"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.env[app.EnvConfig] = c.config
			h.notifier.fail = func(string) error { return fmt.Errorf("550 relay denied") }
			r := h.run("test-email")
			if r.code != c.code || !strings.Contains(r.stderr, c.want) {
				t.Errorf("got %d: %s", r.code, r.stderr)
			}
		})
	}
}

func TestConfigFlagBeforeOrAfterCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "htw.toml")
	if err := os.WriteFile(path, []byte(web1Config), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]string{
		"before":         {"--config", path, "addresses", "1000001", "--json"},
		"before, =":      {"--config=" + path, "addresses", "1000001", "--json"},
		"before, single": {"-config", path, "addresses", "1000001", "--json"},
		"after":          {"addresses", "1000001", "--json", "--config", path},
	} {
		t.Run(name, func(t *testing.T) {
			rows := addressesJSON(t, withServers(newHarness(t)).run(args...))
			if rows["192.0.2.10"].Status != "monitored" {
				t.Errorf("config not used: %+v", rows["192.0.2.10"])
			}
		})
	}
}

// servers needs no config but takes --config, so the same prefix works for
// every command.
func TestServersAcceptsConfigFlag(t *testing.T) {
	for _, args := range [][]string{
		{"--config", "/nonexistent.toml", "servers"},
		{"servers", "--config", "/nonexistent.toml"},
	} {
		h := withServers(newHarness(t))
		if r := h.run(args...); r.code != 0 {
			t.Errorf("%v: got %d: %s", args, r.code, r.stderr)
		}
	}
}

func TestConfigFlagWithoutPath(t *testing.T) {
	r := newHarness(t).run("--config")
	if r.code != 2 || !strings.Contains(r.stderr, "--config needs a path") {
		t.Errorf("got %d: %s", r.code, r.stderr)
	}
}
