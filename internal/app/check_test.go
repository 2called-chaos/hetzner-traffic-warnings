package app_test

import (
	"strings"
	"testing"
	"time"

	"hetzner-traffic-warnings/internal/app"
)

// checkConfig is the real account's Limit Export with made-up addresses:
// .10 = hugo, .11 = lukas (the one Robot sent Warnings for), the subnet is
// disabled. The fixtures hold real Usage for 30 Nov – 3 Dec 2026, recorded at
// 17:09 on 3 Dec (so hours from 17:00 on are 0).
const checkConfig = `
[[address]]
address = "192.0.2.10"
label   = "hugo"
hourly  = "200MB"
daily   = "2000MB"
monthly = "20GB"

[[address]]
address = "192.0.2.11"
label   = "lukas"
hourly  = "3000MB"
daily   = "10000MB"
monthly = "50GB"

[[address]]
address = "192.0.2.12"
hourly  = "2000MB"
daily   = "10000MB"
monthly = "100GB"

[[address]]
address = "192.0.2.13"
hourly  = "1000MB"
daily   = "5000MB"
monthly = "50GB"

[[address]]
address = "2001:db8:10::/64"
enabled = false
hourly  = "100MB"
daily   = "500MB"
monthly = "2GB"
`

func checkHarness(t *testing.T, now time.Time) *harness {
	h := withAccount(newHarness(t))
	h.now = now
	h.env[app.EnvConfig] = checkConfig
	for _, day := range []string{"2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03"} {
		h.robot.on("POST /traffic day "+day+"T00", 200, "traffic_day_"+day+".json")
	}
	return h
}

func at(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", s, berlin)
	if err != nil {
		panic(err)
	}
	return t
}

func warningLines(t *testing.T, r result) []string {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	out := strings.TrimSpace(r.stdout)
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

func trafficCalls(h *harness) []string {
	var calls []string
	for _, c := range h.robot.calls {
		if strings.HasPrefix(c, "POST /traffic") {
			calls = append(calls, c)
		}
	}
	return calls
}

func TestCheckHourlyMatchesRobotEmail(t *testing.T) {
	// Robot emailed at 15:30: "Stündlich: (14:00 - 15:00) 192.0.2.11 3000 MB 3687,768 MB".
	h := checkHarness(t, at("2026-12-03 15:10"))

	lines := warningLines(t, h.run("check", "--dry-run"))

	want := []string{"192.0.2.11 (lukas) over hourly limit 2026-12-03 14:00–15:00: 3687.8 MB / 3000 MB (in 203.3 MB, out 3484.6 MB)"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if calls := trafficCalls(h); len(calls) != 1 {
		t.Errorf("want one traffic request, got %v", calls)
	}
	if len(h.notifier.sent) != 0 {
		t.Errorf("--dry-run must not send, sent %v", h.notifier.sent)
	}
}

func TestCheckLookbackCoversSeveralHours(t *testing.T) {
	// Robot sent hourly Warnings for 11–12, 12–13, 13–14 and 14–15 on 3 Dec.
	// Robot computes from more precise data than the API gives (3134.5462 MB in
	// its email vs 3.0611 GB × 1024 = 3134.57 MB here), so values can differ by
	// up to ~0.05 MB.
	h := checkHarness(t, at("2026-12-03 15:10"))

	lines := warningLines(t, h.run("check", "--dry-run", "--lookback", "5h"))

	want := []string{"11:00–12:00: 3198.4 MB", "12:00–13:00: 3134.6 MB", "13:00–14:00: 3685.7 MB", "14:00–15:00: 3687.8 MB"}
	if len(lines) != len(want) {
		t.Fatalf("want %d Warnings, got:\n%s", len(want), strings.Join(lines, "\n"))
	}
	for i, w := range want {
		if !strings.Contains(lines[i], "192.0.2.11") || !strings.Contains(lines[i], w) {
			t.Errorf("Warning %d: got %q, want it to contain %q", i, lines[i], w)
		}
	}
}

func TestCheckIgnoresHoursNotEndedYet(t *testing.T) {
	// The fixture was recorded at 17:09, so it has real Usage for 15:00–16:00
	// and 16:00–17:00 (over 3000MB? no, but over 1MB certainly). A run at
	// 15:10 must not look at them.
	h := checkHarness(t, at("2026-12-03 15:10"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"1MB\""

	lines := warningLines(t, h.run("check", "--dry-run"))

	if len(lines) != 1 || !strings.Contains(lines[0], "14:00–15:00") {
		t.Errorf("want only the 14:00–15:00 Warning, got:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCheckAcrossMidnight(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 00:10"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"1000MB\""

	lines := warningLines(t, h.run("check", "--dry-run"))

	if len(lines) != 1 || !strings.Contains(lines[0], "2026-12-02 23:00–24:00: 1451.0 MB") {
		t.Errorf("want yesterday's last hour, got:\n%s", strings.Join(lines, "\n"))
	}
	if calls := trafficCalls(h); len(calls) != 1 || !strings.HasSuffix(calls[0], "2026-12-02T00") {
		t.Errorf("want only 2 Dec queried, got %v", calls)
	}
}

func TestCheckLookbackSpanningTwoDays(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 02:10"))

	h.run("check", "--dry-run", "--lookback", "4h")

	calls := trafficCalls(h)
	if len(calls) != 2 || !strings.HasSuffix(calls[0], "2026-12-02T00") || !strings.HasSuffix(calls[1], "2026-12-03T00") {
		t.Errorf("want one request per day, got %v", calls)
	}
}

func TestCheckSkipsDisabledAndMissingLimits(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	// The subnet's 14:00–15:00 Usage (6 MB) is over 1MB but it is disabled;
	// .11 has no hourly limit; .99 is not on the account and has no data.
	h.env[app.EnvConfig] = `
[[address]]
address = "2001:db8:10::/64"
enabled = false
hourly  = "1MB"
[[address]]
address = "192.0.2.11"
daily   = "100000MB"
[[address]]
address = "192.0.2.99"
hourly  = "1MB"
`
	lines := warningLines(t, h.run("check", "--dry-run"))

	if len(lines) != 0 {
		t.Errorf("want no Warnings, got:\n%s", strings.Join(lines, "\n"))
	}
	// Disabled addresses are not even queried.
	for _, f := range h.robot.forms {
		for _, s := range f["subnet[]"] {
			t.Errorf("disabled subnet %s should not be queried", s)
		}
	}
}

func TestCheckLogsUnlistedAddresses(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"3000MB\""

	r := h.run("check", "--dry-run")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	for _, a := range []string{"192.0.2.10", "192.0.2.12", "192.0.2.13", "198.51.100.20", "2001:db8:10::/64", "2001:db8:20::/64"} {
		if !strings.Contains(r.stderr, a) {
			t.Errorf("stderr should note unlisted %s: %s", a, r.stderr)
		}
	}
	if strings.Contains(r.stderr, "192.0.2.11,") || strings.Contains(r.stdout, "192.0.2.10") {
		t.Errorf("listed address noted, or unlisted address warned about:\n%s\n%s", r.stderr, r.stdout)
	}
}

func TestCheckNoTrafficData(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	h.robot.on("POST /traffic day 2026-12-03T00", 200, "traffic_day_empty.json")

	if lines := warningLines(t, h.run("check", "--dry-run")); len(lines) != 0 {
		t.Errorf("want no Warnings, got %v", lines)
	}
}

func TestCheckSendsWithoutDryRun(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))

	r := h.run("check")

	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	if len(h.notifier.sent) != 1 || !strings.Contains(h.notifier.sent[0].subject, "192.0.2.11") {
		t.Errorf("want one Warning sent, got %+v", h.notifier.sent)
	}
}

func TestCheckRobotErrorFails(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	h.robot.on("POST /traffic day 2026-12-03T00", 403, "error_rate_limit.json")

	r := h.run("check", "--dry-run")

	if r.code == 0 || !strings.Contains(r.stderr, "rate limit") {
		t.Errorf("want non-zero exit mentioning the rate limit, got %d: %s", r.code, r.stderr)
	}
}

func TestCheckUsageErrors(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	delete(h.env, app.EnvConfig)
	if r := h.run("check", "--dry-run"); r.code != 2 || !strings.Contains(r.stderr, "needs a config") {
		t.Errorf("no config: got %d: %s", r.code, r.stderr)
	}
	h = checkHarness(t, at("2026-12-03 15:10"))
	if r := h.run("check", "--dry-run", "--lookback", "25h"); r.code != 2 {
		t.Errorf("lookback too long: got %d: %s", r.code, r.stderr)
	}
}
