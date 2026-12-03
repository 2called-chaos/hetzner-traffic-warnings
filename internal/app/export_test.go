package app_test

import (
	"strings"
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

func withAccount(h *harness) *harness {
	withServers(h)
	h.robot.
		on("GET /ip", 200, "ip.json").
		on("GET /subnet", 200, "subnet.json")
	return h
}

// roundTrip feeds export output back as config and returns what `addresses`
// says about the given server.
func roundTrip(t *testing.T, exported, server string) map[string]addressRow {
	t.Helper()
	h := withServers(newHarness(t))
	h.env[app.EnvConfig] = exported
	return addressesJSON(t, h.run("addresses", server, "--json"))
}

func TestExportRoundTrips(t *testing.T) {
	h := withAccount(newHarness(t))

	r := h.run("export")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	web1 := roundTrip(t, r.stdout, "1000001")
	want := map[string]addressRow{
		"192.0.2.10":       {Kind: "ip", Status: "monitored", Hourly: "200MB", Daily: "2000MB", Monthly: "20GB"},
		"192.0.2.11":       {Kind: "ip", Status: "monitored", Hourly: "3000MB", Daily: "10000MB", Monthly: "50GB"},
		"192.0.2.12":       {Kind: "ip", Status: "monitored", Hourly: "2000MB", Daily: "10000MB", Monthly: "100GB"},
		"192.0.2.13":       {Kind: "ip", Status: "monitored", Daily: "5000MB", Monthly: "50GB"}, // hourly 0 = no limit
		"2001:db8:10::/64": {Kind: "subnet", Status: "disabled", Hourly: "100MB", Daily: "500MB", Monthly: "2GB"},
	}
	for addr, w := range want {
		w.Address = addr
		if web1[addr] != w {
			t.Errorf("%s:\n got %+v\nwant %+v", addr, web1[addr], w)
		}
	}
	db1 := roundTrip(t, r.stdout, "db-1")
	if db1["198.51.100.20"].Status != "disabled" || db1["2001:db8:20::/64"].Status != "monitored" {
		t.Errorf("server db-1 wrong: %+v", db1)
	}
	for _, want := range []string{"# Server 1000001 web-1", "# Server 1000002 db-1", "2026-12-03", "1 GB = 1024 MB"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestExportServerFilter(t *testing.T) {
	h := withAccount(newHarness(t))

	r := h.run("export", "--server", "DB-1")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, "192.0.2.") || !strings.Contains(r.stdout, "198.51.100.20") || !strings.Contains(r.stdout, "2001:db8:20::/64") {
		t.Errorf("want only db-1's addresses:\n%s", r.stdout)
	}

	r = withAccount(newHarness(t)).run("export", "--server", "1000001", "--server", "1000002")
	if !strings.Contains(r.stdout, "192.0.2.10") || !strings.Contains(r.stdout, "198.51.100.20") {
		t.Errorf("repeated --server should include both servers:\n%s", r.stdout)
	}

	r = withAccount(newHarness(t)).run("export", "--server", "nope")
	if r.code == 0 || !strings.Contains(r.stderr, "no server named") {
		t.Errorf("unknown server should fail, got %d: %s", r.code, r.stderr)
	}
}

func TestExportOnlyMissing(t *testing.T) {
	h := withAccount(newHarness(t))
	h.env[app.EnvConfig] = web1Config // has 192.0.2.10 and .11

	r := h.run("export", "--only-missing")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if strings.Contains(r.stdout, `"192.0.2.10"`) || strings.Contains(r.stdout, `"192.0.2.11"`) {
		t.Errorf("addresses already in config should be left out:\n%s", r.stdout)
	}
	if !strings.Contains(r.stdout, `"192.0.2.12"`) || !strings.Contains(r.stdout, `"2001:db8:10::/64"`) {
		t.Errorf("missing addresses should be exported:\n%s", r.stdout)
	}
	// The result can be appended to the existing config.
	combined := withServers(newHarness(t))
	combined.env[app.EnvConfig] = web1Config + "\n" + r.stdout
	rows := addressesJSON(t, combined.run("addresses", "1000001", "--json"))
	for addr, row := range rows {
		if row.Status == "not in config" {
			t.Errorf("%s still not in config after appending the export", addr)
		}
	}
}

func TestExportOnlyMissingNeedsConfig(t *testing.T) {
	r := withAccount(newHarness(t)).run("export", "--only-missing")
	if r.code != 2 || !strings.Contains(r.stderr, "needs a config") {
		t.Errorf("want usage error, got %d: %s", r.code, r.stderr)
	}
}

func TestExportAfterRobotDropsLimits(t *testing.T) {
	h := withServers(newHarness(t))
	h.robot.
		on("GET /ip", 200, "ip_after_cutoff.json").
		on("GET /subnet", 200, "subnet_after_cutoff.json")

	r := h.run("export")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if !strings.Contains(r.stdout, "no longer reports traffic limits") {
		t.Errorf("want a comment explaining the missing limits:\n%s", r.stdout)
	}
	rows := roundTrip(t, r.stdout, "1000001")
	for addr, row := range rows {
		if row.Status != "monitored" || row.Hourly != "" || row.Daily != "" || row.Monthly != "" {
			t.Errorf("%s: want monitored without limits, got %+v", addr, row)
		}
	}
}

func TestExportSMTPTemplateWorksUncommented(t *testing.T) {
	h := withAccount(newHarness(t))
	exported := h.run("export").stdout
	if !strings.Contains(exported, "# [smtp]") {
		t.Fatalf("export should offer a commented [smtp] table:\n%s", exported)
	}
	if strings.Contains(h.run("export", "--only-missing").stdout, "[smtp]") {
		t.Error("--only-missing output is appended to a config, so it must not repeat [smtp]")
	}

	// Uncomment the template, keeping its trailing comments.
	var lines []string
	in := false
	for _, l := range strings.Split(exported, "\n") {
		if l == "# [smtp]" {
			in = true
		}
		if in && l == "" {
			in = false
		}
		if in {
			l = strings.TrimPrefix(l, "# ")
		}
		lines = append(lines, l)
	}
	h = checkHarness(t, at("2026-12-03 10:40"))
	h.env[app.EnvConfig] = strings.Join(lines, "\n")
	h.env[app.EnvSMTPPassword] = "x"
	if r := h.run("check"); r.code != 0 {
		t.Errorf("uncommented template should give a working config, got %d: %s", r.code, r.stderr)
	}
}
