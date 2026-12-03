package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// checkConfig is the real account's Limit Export with made-up addresses:
// .10 = hugo, .11 = lukas (the one Robot sent Warnings for), the subnet is
// disabled. The fixtures hold real Usage for 30 Nov – 3 Dec 2026, recorded at
// 17:09 on 3 Dec (so hours from 17:00 on are 0).
const checkConfig = smtpConfig + `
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

const smtpConfig = `
[smtp]
host = "mail.example"
from = "Traffic <traffic@example.com>"
to   = ["ops@example.com", "oncall@example.com"]
`

func checkHarness(t *testing.T, now time.Time) *harness {
	h := withAccount(newHarness(t))
	h.now = now
	h.env[app.EnvConfig] = checkConfig
	for _, day := range []string{"2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03"} {
		h.robot.on("POST /traffic day "+day+"T00", 200, "traffic_day_"+day+".json")
	}
	for _, span := range [][2]string{{"2026-11-01", "2026-11-29"}, {"2026-12-01", "2026-12-01"}, {"2026-12-01", "2026-12-02"}} {
		h.robot.on("POST /traffic month "+span[0]+".."+span[1], 200, "traffic_month_"+span[0]+"_"+span[1]+".json")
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
	h := checkHarness(t, at("2026-12-03 15:40"))

	lines := warningLines(t, h.run("check", "--dry-run"))

	want := []string{"192.0.2.11 (lukas) over hourly limit 2026-12-03 14:00–15:00: 3687.8 MB / 3000 MB (in 203.3 MB, out 3484.6 MB)"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	want = []string{"POST /traffic day 2026-12-03T00", "POST /traffic month 2026-12-01..2026-12-02"}
	if calls := trafficCalls(h); strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Errorf("want one request for today's hours and one for the month so far, got %v", calls)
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
	h := checkHarness(t, at("2026-12-03 15:40"))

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
	h := checkHarness(t, at("2026-12-03 15:40"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nhourly = \"1MB\""

	lines := warningLines(t, h.run("check", "--dry-run"))

	if len(lines) != 1 || !strings.Contains(lines[0], "14:00–15:00") {
		t.Errorf("want only the 14:00–15:00 Warning, got:\n%s", strings.Join(lines, "\n"))
	}
}

func TestCheckAcrossMidnight(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 00:40"))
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
	h := checkHarness(t, at("2026-12-03 02:40"))

	h.run("check", "--dry-run", "--lookback", "4h")

	calls := trafficCalls(h)
	want := []string{"POST /traffic day 2026-12-02T00", "POST /traffic day 2026-12-03T00", "POST /traffic month 2026-12-01..2026-12-02"}
	if strings.Join(calls, ",") != strings.Join(want, ",") {
		t.Errorf("want one request per day plus one for the month, got %v", calls)
	}
}

func TestCheckSkipsDisabledAndMissingLimits(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:40"))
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
	h := checkHarness(t, at("2026-12-03 15:40"))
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
	h := checkHarness(t, at("2026-12-03 15:40"))
	h.robot.on("POST /traffic day 2026-12-03T00", 200, "traffic_day_empty.json")

	if lines := warningLines(t, h.run("check", "--dry-run")); len(lines) != 0 {
		t.Errorf("want no Warnings, got %v", lines)
	}
}

func TestCheckRobotErrorFails(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:40"))
	h.robot.on("POST /traffic day 2026-12-03T00", 403, "error_rate_limit.json")

	r := h.run("check", "--dry-run")

	if r.code == 0 || !strings.Contains(r.stderr, "rate limit") {
		t.Errorf("want non-zero exit mentioning the rate limit, got %d: %s", r.code, r.stderr)
	}
}

func TestCheckUsageErrors(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:40"))
	delete(h.env, app.EnvConfig)
	if r := h.run("check", "--dry-run"); r.code != 2 || !strings.Contains(r.stderr, "needs a config") {
		t.Errorf("no config: got %d: %s", r.code, r.stderr)
	}
	h = checkHarness(t, at("2026-12-03 15:40"))
	if r := h.run("check", "--dry-run", "--lookback", "25h"); r.code != 2 {
		t.Errorf("lookback too long: got %d: %s", r.code, r.stderr)
	}
}

// robotEmails2and3Dec are the Warnings Robot emailed for 2–3 Dec 2026, as
// check describes them. The monthly one is ours: Robot only checks finished
// days and sent it at 02:30 on 3 Dec; we warn within the hour of crossing.
var robotEmails2and3Dec = []string{
	"192.0.2.11 (lukas) over hourly limit 2026-12-02 18:00–19:00: 20380.1 MB / 3000 MB (in 203.1 MB, out 20177.0 MB)",
	"192.0.2.11 (lukas) over daily limit 2026-12-02 00:00–19:00: 27884.3 MB / 10000 MB (in 660.4 MB, out 27224.0 MB)",
	"192.0.2.11 (lukas) over monthly limit 2026-12-01 00:00 – 2026-12-02 19:00: 54.75 GB / 50 GB (in 1.30 GB, out 53.46 GB)",
	"192.0.2.11 (lukas) over daily limit 2026-12-03 00:00–09:00: 10823.1 MB / 10000 MB (in 721.8 MB, out 10101.2 MB)",
	"192.0.2.11 (lukas) over hourly limit 2026-12-03 11:00–12:00: 3198.4 MB / 3000 MB (in 178.8 MB, out 3019.6 MB)",
	"192.0.2.11 (lukas) over hourly limit 2026-12-03 12:00–13:00: 3134.6 MB / 3000 MB (in 204.3 MB, out 2930.3 MB)",
	"192.0.2.11 (lukas) over hourly limit 2026-12-03 13:00–14:00: 3685.7 MB / 3000 MB (in 200.0 MB, out 3485.7 MB)",
	"192.0.2.11 (lukas) over hourly limit 2026-12-03 14:00–15:00: 3687.8 MB / 3000 MB (in 203.3 MB, out 3484.6 MB)",
}

func TestCheckReplayHourlyRunsMatchRobotEmails(t *testing.T) {
	// Robot's emails: hourly 2 Dec 18–19 (20380 MB), daily 2 Dec 00–19
	// (27884 MB), daily 3 Dec 00–09 (10823 MB), hourly 3 Dec 11–15.
	var got []string
	for now := at("2026-12-02 00:40"); !now.After(at("2026-12-03 15:40")); now = now.Add(time.Hour) {
		got = append(got, warningLines(t, checkHarness(t, now).run("check", "--dry-run"))...)
	}

	if strings.Join(got, "\n") != strings.Join(robotEmails2and3Dec, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(robotEmails2and3Dec, "\n"))
	}
}

func TestCheckOneLongRunFindsTheSameWarnings(t *testing.T) {
	// Daily and monthly Warnings name only the hour of the crossing, so one run
	// over 24h finds what hourly runs found, without repeating later hours.
	h := checkHarness(t, at("2026-12-03 15:40"))

	got := warningLines(t, h.run("check", "--dry-run", "--lookback", "24h"))

	if strings.Join(got, "\n") != strings.Join(robotEmails2and3Dec, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(robotEmails2and3Dec, "\n"))
	}
}

func TestCheckDailyCrossedInYesterdaysLastHour(t *testing.T) {
	// 2 Dec: 32145.6 MB by 23:00, 33596.6 MB by 24:00.
	h := checkHarness(t, at("2026-12-03 00:40"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\ndaily = \"33000MB\""

	lines := warningLines(t, h.run("check", "--dry-run"))

	want := "192.0.2.11 over daily limit 2026-12-02 00:00–24:00: 33596.6 MB / 33000 MB"
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Errorf("want %q, got:\n%s", want, strings.Join(lines, "\n"))
	}
}

func TestCheckMonthlyCrossedInLastHourOfPreviousMonth(t *testing.T) {
	// November: 1222.27 GB by 30 Nov 23:00, 1222.66 GB by 24:00.
	h := checkHarness(t, at("2026-12-01 00:40"))
	h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\nmonthly = \"1222.5GB\""

	lines := warningLines(t, h.run("check", "--dry-run"))

	want := "192.0.2.11 over monthly limit 2026-11-01 00:00 – 2026-11-30 24:00: 1222.66 GB / 1222.5 GB"
	if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
		t.Errorf("want %q, got:\n%s", want, strings.Join(lines, "\n"))
	}
	want2 := []string{"POST /traffic day 2026-11-30T00", "POST /traffic month 2026-11-01..2026-11-29"}
	if calls := trafficCalls(h); strings.Join(calls, ",") != strings.Join(want2, ",") {
		t.Errorf("want November's days and 30 Nov's hours, got %v", calls)
	}
}

func TestCheckMonthlyAlreadyOverDoesNotWarnAgain(t *testing.T) {
	// .11 went over 50 GB on 2 Dec; on 3 Dec it is still over but no new
	// monthly Warning is due.
	h := checkHarness(t, at("2026-12-03 10:40"))

	for _, l := range warningLines(t, h.run("check", "--dry-run", "--lookback", "10h")) {
		if strings.Contains(l, "monthly") {
			t.Errorf("unexpected %q", l)
		}
	}
}

func TestCheckDaysWhenClocksChange(t *testing.T) {
	// Every hour key Robot reports holds 102.4 MB, so 24 keys make 2457.6 MB:
	// each key counts once, whatever the clock did that night.
	for _, tc := range []struct{ day, next string }{
		{"2026-03-29", "2026-03-30 00:40"}, // 23 real hours
		{"2026-10-25", "2026-10-26 00:40"}, // 25 real hours
	} {
		t.Run(tc.day, func(t *testing.T) {
			h := checkHarness(t, at(tc.next))
			h.robot.on("POST /traffic day "+tc.day+"T00", 200, "traffic_day_every_hour_100MiB.json")
			h.env[app.EnvConfig] = "[[address]]\naddress = \"192.0.2.11\"\ndaily = \"2400MB\""

			lines := warningLines(t, h.run("check", "--dry-run"))

			want := "192.0.2.11 over daily limit " + tc.day + " 00:00–24:00: 2457.6 MB / 2400 MB"
			if len(lines) != 1 || !strings.HasPrefix(lines[0], want) {
				t.Errorf("want %q, got:\n%s", want, strings.Join(lines, "\n"))
			}
		})
	}
}

func TestCheckDelayFlag(t *testing.T) {
	h := checkHarness(t, at("2026-12-03 15:10"))
	// --delay 0 at 15:10 looks at 14–15 right away.
	lines := warningLines(t, h.run("check", "--dry-run", "--delay", "0"))
	if len(lines) != 1 || !strings.Contains(lines[0], "14:00–15:00") {
		t.Errorf("got %v", lines)
	}
	// The default 30m delay at 15:10 only goes up to 14:40, so 13–14.
	lines = warningLines(t, h.run("check", "--dry-run"))
	if len(lines) != 1 || !strings.Contains(lines[0], "13:00–14:00") {
		t.Errorf("got %v", lines)
	}
	if r := h.run("check", "--dry-run", "--delay", "-5m"); r.code != 2 {
		t.Errorf("negative delay: got %d", r.code)
	}
}
