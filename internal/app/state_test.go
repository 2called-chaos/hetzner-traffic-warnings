package app_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/2called-chaos/hetzner-traffic-warnings/internal/app"
)

// stateHarness is checkHarness with a state file in a fresh directory that
// does not exist yet.
func stateHarness(t *testing.T, now time.Time) (*harness, string) {
	path := filepath.Join(t.TempDir(), "state", "state.json")
	h := checkHarness(t, now)
	h.env[app.EnvConfig] = "state_file = " + quote(path) + "\n" + checkConfig
	return h, path
}

func quote(s string) string { b, _ := json.Marshal(s); return string(b) }

// stateFile mirrors the JSON written by the state store.
type stateFile struct {
	Version          int        `json:"version"`
	LastSuccess      *time.Time `json:"last_success"`
	NextFrom         *time.Time `json:"next_from"`
	FailedRuns       int        `json:"failed_runs"`
	FailureAlertSent bool       `json:"failure_alert_sent"`
	Sent             []struct {
		Address     string    `json:"address"`
		Kind        string    `json:"kind"`
		PeriodStart time.Time `json:"period_start"`
	} `json:"sent"`
}

func readState(t *testing.T, path string) stateFile {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading state: %v", err)
	}
	var s stateFile
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatalf("state is not JSON: %v\n%s", err, b)
	}
	return s
}

func writeState(t *testing.T, path, doc string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
}

func subjects(h *harness) []string {
	var out []string
	for _, m := range h.notifier.sent {
		out = append(out, m.subject)
	}
	return out
}

func mustRun(t *testing.T, h *harness, args ...string) result {
	t.Helper()
	r := h.run(args...)
	if r.code != 0 {
		t.Fatalf("exit code %d, stderr: %s", r.code, r.stderr)
	}
	return r
}

func TestStateRecordsSentWarningsAndCreatesFile(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-02 19:40"))

	mustRun(t, h, "check")

	s := readState(t, path)
	if s.LastSuccess == nil || !s.LastSuccess.Equal(at("2026-12-02 19:40")) || s.FailedRuns != 0 {
		t.Errorf("want last success at 19:10 and no failures, got %+v", s)
	}
	var got []string
	for _, e := range s.Sent {
		got = append(got, e.Address+" "+e.Kind+" "+e.PeriodStart.In(berlin).Format("2006-01-02 15:04"))
	}
	want := []string{"192.0.2.11 hourly 2026-12-02 18:00", "192.0.2.11 daily 2026-12-02 00:00", "192.0.2.11 monthly 2026-12-01 00:00"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("sent:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("state file should be private (0600): %v %v", info.Mode(), err)
	}
}

func TestStateNoRepeatInSamePeriod(t *testing.T) {
	h, _ := stateHarness(t, at("2026-12-02 19:40"))
	mustRun(t, h, "check")
	h.notifier.sent = nil

	// A wider window than needed finds the same three Warnings again.
	h.now = at("2026-12-02 19:40")
	r := mustRun(t, h, "check", "--lookback", "2h")

	if len(h.notifier.sent) != 0 {
		t.Errorf("nothing new should be sent, got %v", subjects(h))
	}
	if !strings.Contains(r.stderr, "0 Warning(s) (and 3 sent before)") {
		t.Errorf("stderr should say they were sent before: %s", r.stderr)
	}
}

func TestStateCatchesUpAfterGap(t *testing.T) {
	h, _ := stateHarness(t, at("2026-12-03 10:40"))
	mustRun(t, h, "check")
	if len(h.notifier.sent) != 0 {
		t.Fatalf("nothing due at 10:10, got %v", subjects(h))
	}

	// Five missed runs: the 15:10 run covers 11:00–15:00, not just 14–15.
	h.now = at("2026-12-03 15:40")
	mustRun(t, h, "check")

	want := []string{
		"[traffic] 192.0.2.11 over hourly limit: 3.12 GB / 2.93 GB",
		"[traffic] 192.0.2.11 over hourly limit: 3.06 GB / 2.93 GB",
		"[traffic] 192.0.2.11 over hourly limit: 3.60 GB / 2.93 GB",
		"[traffic] 192.0.2.11 over hourly limit: 3.60 GB / 2.93 GB",
	}
	if strings.Join(subjects(h), "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s\nwant:\n%s", strings.Join(subjects(h), "\n"), strings.Join(want, "\n"))
	}
}

func TestStateCatchUpIsCappedAt24Hours(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-03 15:40"))
	writeState(t, path, `{"version":1,"last_success":"2026-11-30T10:10:00+01:00","next_from":"2026-11-30T10:10:00+01:00","failed_runs":0,"failure_alert_sent":false,"sent":[]}`)

	r := mustRun(t, h, "check")

	// The last 24 hours hold exactly the eight Warnings Robot emailed.
	if len(h.notifier.sent) != len(robotEmails2and3Dec) {
		t.Errorf("want %d Warnings, got:\n%s", len(robotEmails2and3Dec), strings.Join(subjects(h), "\n"))
	}
	if !strings.Contains(r.stderr, "catching up only the last 24h") || !strings.Contains(r.stderr, "hours ending 2026-12-02 15:10") {
		t.Errorf("stderr should explain the cap: %s", r.stderr)
	}
	for _, c := range trafficCalls(h) {
		if strings.Contains(c, "2026-11-30T00") || strings.Contains(c, "2026-12-01T00") {
			t.Errorf("should not query days before the cap: %s", c)
		}
	}
}

func TestStateForgetsOldWarnings(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-03 10:40"))
	writeState(t, path, `{"version":1,"last_success":"2026-12-03T09:10:00+01:00","next_from":"2026-12-03T09:10:00+01:00","failed_runs":0,"failure_alert_sent":false,"sent":[
		{"address":"192.0.2.11","kind":"monthly","period_start":"2026-09-01T00:00:00+02:00","sent_at":"2026-09-20T03:10:00+02:00"},
		{"address":"192.0.2.11","kind":"monthly","period_start":"2026-11-01T00:00:00+01:00","sent_at":"2026-11-16T19:10:00+01:00"},
		{"address":"192.0.2.11","kind":"daily","period_start":"2026-12-03T00:00:00+01:00","sent_at":"2026-12-03T09:10:00+01:00"}]}`)

	mustRun(t, h, "check")

	s := readState(t, path)
	var kept []string
	for _, e := range s.Sent {
		kept = append(kept, e.PeriodStart.In(berlin).Format("2006-01-02"))
	}
	if strings.Join(kept, ",") != "2026-11-01,2026-12-03" {
		t.Errorf("want September dropped (over ~2 months old), November kept, got %v", kept)
	}
}

func TestStateFailureEmailOnThirdFailedRunOnly(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-03 10:40"))
	h.robot.on("POST /traffic day 2026-12-03T00", 403, "error_rate_limit.json")

	for run := 1; run <= 4; run++ {
		h.now = at("2026-12-03 10:40").Add(time.Duration(run-1) * time.Hour)
		if r := h.run("check"); r.code != 1 {
			t.Fatalf("run %d: want exit code 1, got %d", run, r.code)
		}
		s := readState(t, path)
		if s.FailedRuns != run {
			t.Errorf("run %d: failed_runs = %d", run, s.FailedRuns)
		}
		wantSent := 0
		if run >= 3 {
			wantSent = 1
		}
		if len(h.notifier.sent) != wantSent {
			t.Errorf("run %d: want %d failure email(s) in total, got %v", run, wantSent, subjects(h))
		}
	}
	m := h.notifier.sent[0]
	if m.subject != "[traffic] check failed 3 times in a row" || !strings.Contains(m.body, "rate limit") || !strings.Contains(m.body, "Last successful run: never") {
		t.Errorf("failure email:\n%s\n%s", m.subject, m.body)
	}

	// The next successful run resets the count and catches up from the first
	// failed run's window (10:10 minus 1h).
	h.robot.on("POST /traffic day 2026-12-03T00", 200, "traffic_day_2026-12-03.json")
	h.now = at("2026-12-03 15:40")
	r := mustRun(t, h, "check")
	s := readState(t, path)
	if s.FailedRuns != 0 || s.FailureAlertSent {
		t.Errorf("success should reset failures, got %+v", s)
	}
	if !strings.Contains(r.stderr, "hours ending 2026-12-03 09:10") {
		t.Errorf("want catch-up from the first failed run's window: %s", r.stderr)
	}
}

func TestStateUnsentWarningIsRetried(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-02 19:40"))
	h.notifier.fail = func(subject string) error {
		if strings.Contains(subject, "daily") {
			return errors.New("421 try again later")
		}
		return nil
	}
	if r := h.run("check"); r.code != 1 {
		t.Fatalf("want exit code 1, got %d: %s", r.code, r.stderr)
	}
	if s := readState(t, path); len(s.Sent) != 2 || s.LastSuccess != nil {
		t.Fatalf("only the two sent Warnings are recorded, and the run is not a success: %+v", s)
	}

	h.notifier.fail = nil
	h.notifier.sent = nil
	h.now = at("2026-12-02 20:40")
	mustRun(t, h, "check")

	if got := subjects(h); len(got) != 1 || !strings.Contains(got[0], "daily") {
		t.Errorf("want only the daily Warning retried, got %v", got)
	}
}

func TestStateDryRunLeavesStateAlone(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-02 19:40"))
	mustRun(t, h, "check", "--dry-run")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("--dry-run must not create the state file: %v", err)
	}

	mustRun(t, h, "check")
	before, _ := os.ReadFile(path)
	h.now = at("2026-12-02 19:40")
	r := mustRun(t, h, "check", "--dry-run", "--lookback", "2h")
	after, _ := os.ReadFile(path)

	if string(before) != string(after) {
		t.Errorf("--dry-run changed the state file")
	}
	if strings.TrimSpace(r.stdout) != "" {
		t.Errorf("--dry-run should skip Warnings already sent, got:\n%s", r.stdout)
	}
}

func TestStateCorruptFileIsAnError(t *testing.T) {
	h, path := stateHarness(t, at("2026-12-02 19:40"))
	writeState(t, path, `{"version":1,"sent":[`)

	r := h.run("check")

	if r.code != 1 || !strings.Contains(r.stderr, "damaged") {
		t.Errorf("want a clear error, got %d: %s", r.code, r.stderr)
	}
	if b, _ := os.ReadFile(path); string(b) != `{"version":1,"sent":[` {
		t.Errorf("a damaged state file must be left as it is, got %s", b)
	}
	if len(h.robot.calls) != 0 || len(h.notifier.sent) != 0 {
		t.Errorf("nothing should happen: calls %v, sent %v", h.robot.calls, subjects(h))
	}
}

func TestStateDelayWaitsForRobotsData(t *testing.T) {
	// traffic_day_2026-12-03.json was recorded at 17:09, before Robot had
	// published 16:00–17:00 (it read 0); the _after_17 copy has the value
	// Robot published later (3268.4 MB, over .11's 3000MB).
	runs := func(t *testing.T, args ...string) []string {
		h, _ := stateHarness(t, at("2026-12-03 17:10"))
		mustRun(t, h, append([]string{"check"}, args...)...)
		h.robot.on("POST /traffic day 2026-12-03T00", 200, "traffic_day_2026-12-03_after_17.json")
		h.now = at("2026-12-03 17:40")
		mustRun(t, h, append([]string{"check"}, args...)...)
		return subjects(h)
	}

	if got := runs(t); len(got) != 2 || !strings.Contains(got[1], "3.19 GB") {
		t.Errorf("with the default delay, 16–17 should be warned about at 17:40, got %v", got)
	}
	// Without the delay, the 17:10 run takes the unpublished hour as 0 and the
	// next run starts after it: the Warning is lost.
	if got := runs(t, "--delay", "0"); strings.Contains(strings.Join(got, ","), "3.19 GB") {
		t.Errorf("expected the --delay 0 runs to miss 16–17, got %v", got)
	}
}
