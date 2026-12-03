# 07: Optional state file

**What to build:** When a state file path is configured, `check` remembers what it did (ADR 0001). It never sends the same Warning twice, catches up on all complete hours since the last successful run (at most 24 hours back), and sends one failure email when 3 runs in a row have failed. Without a state file, behaviour stays as in 04 (stateless, `--lookback`).

**Blocked by:** 05, 06

**Status:** ready-for-agent

- [x] Sent Warnings are recorded per address, Limit Period kind and period; a second run in the same period sends nothing new
- [x] After a 5-hour gap, Warnings for the missed hours are sent; a gap longer than 24 hours only catches up the last 24
- [x] The last successful run and the count of failed runs in a row are stored; entries older than about 2 months are removed
- [x] The third failed run in a row sends one failure email; no further failure emails until a run succeeds
- [x] A Warning is only recorded as sent after it was actually sent; `--dry-run` doesn't change the state
- [x] Missing state file is created; a corrupt one gives a clear error rather than silently starting over

## Comments

- Done on branch `07-state-file`, on top of 06. Config gains a top-level `state_file` (must come before `[smtp]`/`[[address]]`; `export` prints it commented out).
- State JSON (version 1, written atomically, mode 0600, directory created): `last_success`, `next_from`, `failed_runs`, `failure_alert_sent`, and `sent` entries `{address, kind, period_start, sent_at}`. A period is identified by kind plus its start (hour / midnight / 1st), which stays unique on the October clock change.
- Window with state: from `next_from` (capped at 24h, with a note on stderr) to now. `next_from` is the last successful run's start or, while runs fail, the first failed run's window start, so a failure on the very first run doesn't lose hours. An explicit `--lookback` overrides it (sent Warnings are still skipped). The first run ever uses `--lookback` (default 1h).
- A Warning is recorded only after `Send` returned; a partly failed run records the ones that went out, isn't a success, and the next run retries only the rest.
- Pruning: `sent` entries whose period started more than 62 days ago are dropped on success.
- Failure email: on the 3rd failed run in a row, once, with the last success and latest error; reset on success. Only failures after the state file was read count (bad flags/config/unreadable state can't be recorded).
- `--dry-run` reads the state (skips Warnings already sent, uses the catch-up window) but never writes it. A damaged state file is an error naming the file, and is left untouched.
- Not handled: two runs at the same time (no lock) could both send the same Warning. Schedulers that don't overlap runs (systemd timers don't) avoid this.
