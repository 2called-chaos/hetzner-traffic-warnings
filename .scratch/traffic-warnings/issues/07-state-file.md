# 07: Optional state file

**What to build:** When a state file path is configured, `check` remembers what it did (ADR 0001). It never sends the same Warning twice, catches up on all complete hours since the last successful run (at most 24 hours back), and sends one failure email when 3 runs in a row have failed. Without a state file, behaviour stays as in 04 (stateless, `--lookback`).

**Blocked by:** 05, 06

**Status:** ready-for-agent

- [ ] Sent Warnings are recorded per address, Limit Period kind and period; a second run in the same period sends nothing new
- [ ] After a 5-hour gap, Warnings for the missed hours are sent; a gap longer than 24 hours only catches up the last 24
- [ ] The last successful run and the count of failed runs in a row are stored; entries older than about 2 months are removed
- [ ] The third failed run in a row sends one failure email; no further failure emails until a run succeeds
- [ ] A Warning is only recorded as sent after it was actually sent; `--dry-run` doesn't change the state
- [ ] Missing state file is created; a corrupt one gives a clear error rather than silently starting over
