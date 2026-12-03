# 05: Daily and monthly Warnings

**What to build:** `check` also warns about daily and monthly Traffic Limits, as soon as they are crossed. Daily: the running total of the day's complete hours first goes over the daily limit. Monthly: the month's earlier complete days plus today's complete hours first go over the monthly limit. Each Warning names the hour in which the limit was crossed and the window so far (daily: midnight to the end of that hour; monthly: the 1st to the end of that hour). Monthly deliberately fires sooner than Robot did (see spec).

**Blocked by:** 04

**Status:** ready-for-agent

- [x] A daily crossing mid-day produces one Warning for the hour it was crossed, not for later hours that day
- [x] A run at 00:10 finds a daily crossing in yesterday's last hour
- [x] Monthly Usage uses `type=month` per-day data for earlier days (`to` includes the day; queries cannot cross a month boundary) plus today's hours
- [x] A run on the 1st at 00:10 finds a monthly crossing in the previous month's last hour
- [x] Days when the clocks change (March, October) don't crash or double-count; whatever hours the API reports are used
- [x] Acceptance: replaying a recording of 2–3 December 2026 (made-up IPs) with `--dry-run` reproduces the received Robot Warnings: hourly 2 Dec 18:00–19:00 (20380 MB), daily 2 Dec 00:00–19:00 (27884 MB), daily 3 Dec 00:00–09:00 (10823 MB), hourly 3 Dec 11:00–15:00 (four Warnings); the monthly one fires at the crossing on 2 Dec 18:00–19:00 instead of Robot's 02:30 the next day

## Comments

- Done on branch `05-daily-and-monthly`. `warn.Find` now takes the day's hours from midnight plus per-day Usage of the month's earlier days (`robot.DailyTraffic`, `type=month`), and walks running totals per address and day; a daily or monthly Warning is due only in the hour the total first goes over. Stateless: a total that was already over before the window never warns again.
- Cost per run: one request per day in the window, plus one per month when any monthly limit is set (none when the window's days are all the 1st).
- Replaying hourly runs from 2 Dec 00:10 to 3 Dec 15:10 gives exactly Robot's emails plus our earlier monthly Warning; a single `--lookback 24h` run at 15:10 gives the same eight lines.
- Clock-change days: hour keys are mapped with `time.Date`, so on 29 Mar "02" lands on 03:00 alongside "03"; each reported key is counted once. Robot's exact keys on those days are unconfirmed (our account had no data then), so the test uses a made-up fixture with 24 keys.
- Live dry-run at 20:44 on 3 Dec (24h lookback) matches the fixtures and adds the new hours since.
