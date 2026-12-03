# 04: `check` with hourly Warnings, stateless, `--dry-run`

**What to build:** The first end-to-end check. `check --dry-run --lookback <dur>` fetches hour-by-hour Usage for all enabled Monitored Addresses in one batched traffic request per day, and prints every hourly Warning whose hour ended inside the lookback window (default 1 hour). It also logs every IP or subnet on the account that the config doesn't list. No state is kept between runs (ADR 0001, stateless mode).

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] Hours follow Europe/Berlin local time as the API reports them; `"14"` means 14:00–15:00
- [ ] A full day is queried as `from=<d>T00`, `to=<d>T24`; a lookback crossing midnight queries yesterday separately (queries cannot cross a day boundary)
- [ ] Only hours that ended before "now" count; incomplete hours, which the API returns as `0`, are ignored
- [ ] An hour whose `sum` × 1024 MB exceeds the hourly Traffic Limit produces one Warning
- [ ] Disabled addresses and addresses without an hourly limit produce no Warnings; addresses missing from the response are treated as no Usage
- [ ] Addresses on the account but not in the config are logged, never warned about
- [ ] `--dry-run` prints Warnings instead of sending them; nothing is sent in this ticket
- [ ] A run makes no more traffic requests than days in the window; API errors exit non-zero
