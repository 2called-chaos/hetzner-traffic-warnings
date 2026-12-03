# 04: `check` with hourly Warnings, stateless, `--dry-run`

**What to build:** The first end-to-end check. `check --dry-run --lookback <dur>` fetches hour-by-hour Usage for all enabled Monitored Addresses in one batched traffic request per day, and prints every hourly Warning whose hour ended inside the lookback window (default 1 hour). It also logs every IP or subnet on the account that the config doesn't list. No state is kept between runs (ADR 0001, stateless mode).

**Blocked by:** 02

**Status:** ready-for-agent

- [x] Hours follow Europe/Berlin local time as the API reports them; `"14"` means 14:00–15:00
- [x] A full day is queried as `from=<d>T00`, `to=<d>T24`; a lookback crossing midnight queries yesterday separately (queries cannot cross a day boundary)
- [x] Only hours that ended before "now" count; incomplete hours, which the API returns as `0`, are ignored
- [x] An hour whose `sum` × 1024 MB exceeds the hourly Traffic Limit produces one Warning
- [x] Disabled addresses and addresses without an hourly limit produce no Warnings; addresses missing from the response are treated as no Usage
- [x] Addresses on the account but not in the config are logged, never warned about
- [x] `--dry-run` prints Warnings instead of sending them; nothing is sent in this ticket
- [x] A run makes no more traffic requests than days in the window; API errors exit non-zero

## Comments

- Done on branch `04-check-hourly` (stacked on 03). Checked live at 17:11 with `--lookback 8h`: Warnings for 192.0.2.11 at 11–12, 12–13, 13–14 and 14–15 match Robot's emails, plus 15–16, for which Robot's email would have arrived at 16:30. Also found: when Robot has no data, `data` is an empty JSON array `[]`; the client handles it. Robot's emails are computed from more precise data than the API gives (4 decimals of a GB), so MB values can differ by about 0.05 MB. Without `--dry-run`, `check` uses the notifier given to it; the real binary has none until ticket 06, so it says so and exits 1. `--lookback` is capped at 24h.
