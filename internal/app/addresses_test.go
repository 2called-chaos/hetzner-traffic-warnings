package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// Config for server web-1 (fixture server.json): .10 monitored, .11 disabled,
// .12 and .13 and the subnet not in config. Written with mixed-case units and
// an upper-case IPv6 address to check normalisation.
const web1Config = `
[[address]]
address = "192.0.2.10"
label   = "hugo"
hourly  = "200MB"
daily   = "2000MB"
monthly = "20GB"

[[address]]
address = "192.0.2.11"
label   = "lukas"
enabled = false
hourly  = "3000 mb"
daily   = "10000MB"
monthly = "50gb"

[[address]]
address = "2001:DB8:99::/64"
monthly = "2GB"
`

func withServers(h *harness) *harness {
	h.robot.
		on("GET /server", 200, "server.json").
		on("GET /server/1000002/cancellation", 200, "server_1000002_cancellation.json")
	return h
}

type addressRow struct {
	Address, Kind, Status, Label, Hourly, Daily, Monthly string
}

func addressesJSON(t *testing.T, r result) map[string]addressRow {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	var rows []addressRow
	if err := json.Unmarshal([]byte(r.stdout), &rows); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, r.stdout)
	}
	byAddr := map[string]addressRow{}
	for _, row := range rows {
		byAddr[row.Address] = row
	}
	return byAddr
}

func TestAddressesMarksConfigCoverage(t *testing.T) {
	h := withServers(newHarness(t))
	h.env[app.EnvConfig] = web1Config

	rows := addressesJSON(t, h.run("addresses", "1000001", "--json"))

	want := map[string]addressRow{
		"192.0.2.10":       {Kind: "ip", Status: "monitored", Label: "hugo", Hourly: "200MB", Daily: "2000MB", Monthly: "20GB"},
		"192.0.2.11":       {Kind: "ip", Status: "disabled", Label: "lukas", Hourly: "3000MB", Daily: "10000MB", Monthly: "50GB"},
		"192.0.2.12":       {Kind: "ip", Status: "not in config"},
		"192.0.2.13":       {Kind: "ip", Status: "not in config"},
		"2001:db8:10::/64": {Kind: "subnet", Status: "not in config"},
	}
	if len(rows) != len(want) {
		t.Fatalf("want %d rows, got %d: %+v", len(want), len(rows), rows)
	}
	for addr, w := range want {
		w.Address = addr
		if rows[addr] != w {
			t.Errorf("%s:\n got %+v\nwant %+v", addr, rows[addr], w)
		}
	}
}

func TestAddressesByNameTable(t *testing.T) {
	h := withServers(newHarness(t))
	h.env[app.EnvConfig] = web1Config

	r := h.run("addresses", "WEB-1")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	for _, want := range []string{"Server 1000001 web-1", "192.0.2.10", "monitored", "hugo", "192.0.2.11", "disabled", "2001:db8:10::/64", "not in config"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("table missing %q:\n%s", want, r.stdout)
		}
	}
}

func TestAddressesConfigFromFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "htw.toml")
	if err := os.WriteFile(path, []byte(web1Config), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("flag", func(t *testing.T) {
		h := withServers(newHarness(t))
		rows := addressesJSON(t, h.run("addresses", "--config", path, "1000001", "--json"))
		if rows["192.0.2.10"].Status != "monitored" {
			t.Errorf("config from --config not used: %+v", rows["192.0.2.10"])
		}
	})
	t.Run("env file", func(t *testing.T) {
		h := withServers(newHarness(t))
		h.env[app.EnvConfigFile] = path
		h.env[app.EnvConfig] = "this is ignored because the file wins"
		rows := addressesJSON(t, h.run("addresses", "1000001", "--json"))
		if rows["192.0.2.10"].Status != "monitored" {
			t.Errorf("config from $%s not used: %+v", app.EnvConfigFile, rows["192.0.2.10"])
		}
	})
}

func TestAddressesWithoutConfig(t *testing.T) {
	h := withServers(newHarness(t))

	r := h.run("addresses", "1000001", "--json")

	rows := addressesJSON(t, r)
	for addr, row := range rows {
		if row.Status != "not in config" {
			t.Errorf("%s: want not in config, got %s", addr, row.Status)
		}
	}
	if !strings.Contains(r.stderr, "no config") {
		t.Errorf("stderr should note that no config was given: %s", r.stderr)
	}
}

func TestAddressesUnknownServer(t *testing.T) {
	for _, ref := range []string{"42", "nope"} {
		h := withServers(newHarness(t))
		r := h.run("addresses", ref)
		if r.code == 0 || !strings.Contains(r.stderr, "servers") {
			t.Errorf("%s: want error pointing to `servers`, got %d: %s", ref, r.code, r.stderr)
		}
	}
}

func TestAddressesNeedsServer(t *testing.T) {
	r := newHarness(t).run("addresses")
	if r.code != 2 {
		t.Errorf("want exit 2, got %d: %s", r.code, r.stderr)
	}
}

func TestInvalidConfig(t *testing.T) {
	cases := map[string]struct{ doc, want string }{
		"bad unit":         {"[[address]]\naddress = \"192.0.2.10\"\nhourly = \"200KB\"", "unknown unit"},
		"no unit":          {"[[address]]\naddress = \"192.0.2.10\"\ndaily = \"2000\"", "with a unit"},
		"zero":             {"[[address]]\naddress = \"192.0.2.10\"\ndaily = \"0MB\"", "positive"},
		"duplicate":        {"[[address]]\naddress = \"2001:db8::/64\"\n[[address]]\naddress = \"2001:DB8::/64\"", "duplicate"},
		"unknown key":      {"[[address]]\naddress = \"192.0.2.10\"\nweekly = \"1GB\"", "unknown key"},
		"bad address":      {"[[address]]\naddress = \"hugo.example\"", "not a valid IP"},
		"host bits":        {"[[address]]\naddress = \"2001:db8::1/64\"", "did you mean 2001:db8::/64"},
		"missing address":  {"[[address]]\nlabel = \"x\"", "\"address\" is required"},
		"not toml":         {"[[address]\n", "config $HTW_CONFIG"},
		"secret in config": {"password = \"hunter2\"", "unknown key"},
		"smtp password":    {"[smtp]\nhost = \"mail.example\"\nfrom = \"a@example.com\"\nto = [\"b@example.com\"]\npassword = \"hunter2\"", "unknown key"},
		"smtp no host":     {"[smtp]\nfrom = \"a@example.com\"\nto = [\"b@example.com\"]", "\"host\" is required"},
		"smtp bad tls":     {"[smtp]\nhost = \"mail.example\"\ntls = \"ssl\"\nfrom = \"a@example.com\"\nto = [\"b@example.com\"]", "\"tls\" must be"},
		"smtp bad from":    {"[smtp]\nhost = \"mail.example\"\nfrom = \"nobody\"\nto = [\"b@example.com\"]", "\"from\" \"nobody\" is not an email"},
		"smtp no to":       {"[smtp]\nhost = \"mail.example\"\nfrom = \"a@example.com\"", "at least one recipient"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := withServers(newHarness(t))
			h.env[app.EnvConfig] = c.doc
			r := h.run("addresses", "1000001")
			if r.code == 0 {
				t.Fatal("want non-zero exit code")
			}
			if !strings.Contains(r.stderr, c.want) {
				t.Errorf("stderr missing %q: %s", c.want, r.stderr)
			}
			if len(h.robot.calls) != 0 {
				t.Errorf("invalid config should fail before calling Robot, got %v", h.robot.calls)
			}
		})
	}
}
