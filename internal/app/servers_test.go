package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

func TestServersTable(t *testing.T) {
	h := newHarness(t)
	h.robot.
		on("GET /server", 200, "server.json").
		on("GET /server/1000002/cancellation", 200, "server_1000002_cancellation.json")

	r := h.run("servers")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("want header + 2 rows, got:\n%s", r.stdout)
	}
	wantFields := [][]string{
		{"NUMBER", "NAME", "PRODUCT", "DC", "IPV4", "IPV6", "STATUS"},
		{"1000001", "web-1", "Server Auction", "FSN1-DC13", "192.0.2.10", "2001:db8:10::/64", "ready"},
		{"1000002", "db-1", "AX41-NVMe", "HEL1-DC2", "198.51.100.20", "2001:db8:20::/64", "cancelled until 2026-12-31"},
	}
	for i, want := range wantFields {
		for _, f := range want {
			if !strings.Contains(lines[i], f) {
				t.Errorf("line %d %q: missing %q", i, lines[i], f)
			}
		}
	}
}

func TestServersJSON(t *testing.T) {
	h := newHarness(t)
	h.robot.
		on("GET /server", 200, "server.json").
		on("GET /server/1000002/cancellation", 200, "server_1000002_cancellation.json")

	r := h.run("servers", "--json")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	var got []struct {
		Number           int      `json:"number"`
		Name             string   `json:"name"`
		Cancelled        bool     `json:"cancelled"`
		CancellationDate string   `json:"cancellation_date"`
		IPs              []string `json:"ips"`
		Subnets          []string `json:"subnets"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, r.stdout)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 servers, got %d", len(got))
	}
	if got[0].Name != "web-1" || len(got[0].IPs) != 4 || got[0].Subnets[0] != "2001:db8:10::/64" || got[0].Cancelled {
		t.Errorf("server 1 wrong: %+v", got[0])
	}
	if !got[1].Cancelled || got[1].CancellationDate != "2026-12-31" {
		t.Errorf("server 2 should be cancelled until 2026-12-31: %+v", got[1])
	}
}

func TestServersNoServers(t *testing.T) {
	h := newHarness(t)
	h.robot.on("GET /server", 404, "error_server_not_found.json")

	r := h.run("servers")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if strings.Count(r.stdout, "\n") != 1 {
		t.Errorf("want only the header, got:\n%s", r.stdout)
	}
}

func TestServersWrongCredentials(t *testing.T) {
	h := newHarness(t)
	h.env[app.EnvRobotPassword] = "wrong"

	r := h.run("servers")

	if r.code == 0 {
		t.Fatal("want non-zero exit code")
	}
	for _, want := range []string{"401", "credentials", "3 failed logins"} {
		if !strings.Contains(r.stderr, want) {
			t.Errorf("stderr missing %q: %s", want, r.stderr)
		}
	}
}

func TestServersRateLimited(t *testing.T) {
	h := newHarness(t)
	h.robot.on("GET /server", 403, "error_rate_limit.json")

	r := h.run("servers")

	if r.code == 0 {
		t.Fatal("want non-zero exit code")
	}
	if !strings.Contains(r.stderr, "rate limit") {
		t.Errorf("stderr should mention the rate limit: %s", r.stderr)
	}
}

func TestMissingCredentials(t *testing.T) {
	h := newHarness(t)
	delete(h.env, app.EnvRobotUser)
	delete(h.env, app.EnvRobotPassword)

	r := h.run("servers")

	if r.code == 0 {
		t.Fatal("want non-zero exit code")
	}
	if !strings.Contains(r.stderr, app.EnvRobotUser) || !strings.Contains(r.stderr, app.EnvRobotPassword) {
		t.Errorf("stderr should name both variables: %s", r.stderr)
	}
	if len(h.robot.calls) != 0 {
		t.Errorf("no request should be made without credentials, got %v", h.robot.calls)
	}
}

func TestUnknownCommand(t *testing.T) {
	r := newHarness(t).run("frobnicate")
	if r.code != 2 || !strings.Contains(r.stderr, "unknown command") {
		t.Errorf("want exit 2 with usage, got %d: %s", r.code, r.stderr)
	}
}
