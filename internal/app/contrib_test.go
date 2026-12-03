package app_test

import (
	"testing"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// The example config in contrib/ must stay valid.
func TestContribExampleConfig(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:40"))
	delete(h.env, app.EnvConfig)
	h.env[app.EnvConfigFile] = "../../contrib/config.example.toml"

	r := h.run("check", "--dry-run")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
}
