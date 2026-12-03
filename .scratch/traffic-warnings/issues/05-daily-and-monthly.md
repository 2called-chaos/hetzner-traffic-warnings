# 05: Daily and monthly Warnings

**What to build:** `check` also warns about daily and monthly Traffic Limits, as soon as they are crossed. Daily: the running total of the day's complete hours first goes over the daily limit. Monthly: the month's earlier complete days plus today's complete hours first go over the monthly limit. Each Warning names the hour in which the limit was crossed and the window so far (daily: midnight to the end of that hour; monthly: the 1st to the end of that hour). Monthly deliberately fires sooner than Robot did (see spec).

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] A daily crossing mid-day produces one Warning for the hour it was crossed, not for later hours that day
- [ ] A run at 00:10 finds a daily crossing in yesterday's last hour
- [ ] Monthly Usage uses `type=month` per-day data for earlier days (`to` includes the day; queries cannot cross a month boundary) plus today's hours
- [ ] A run on the 1st at 00:10 finds a monthly crossing in the previous month's last hour
- [ ] Days when the clocks change (March, October) don't crash or double-count; whatever hours the API reports are used
- [ ] Acceptance: replaying a recording of 2–3 December 2026 (made-up IPs) with `--dry-run` reproduces the received Robot Warnings: hourly 2 Dec 18:00–19:00 (20380 MB), daily 2 Dec 00:00–19:00 (27884 MB), daily 3 Dec 00:00–09:00 (10823 MB), hourly 3 Dec 11:00–15:00 (four Warnings); the monthly one fires at the crossing on 2 Dec 18:00–19:00 instead of Robot's 02:30 the next day
