# Spec: Self-hosted Traffic Limit Reporting

Status: ready-for-agent

## Problem Statement

Hetzner removes Robot's "Traffic Limit Reporting" on 12 January 2027. Until then, a customer can set an hourly, daily and monthly Traffic Limit per IP and per subnet, and Robot emails a Warning when Usage goes over one. After the removal, nobody tells the customer when a Monitored Address suddenly uses far more traffic than expected (a compromised box, a runaway backup, a misbehaving service). Hetzner considers the feature too little used to modernise, yet the data it needs is still available through the Robot Webservice's traffic endpoint.

## Solution

A small, open-source command-line tool that reproduces Traffic Limit Reporting outside Robot. The customer exports their current limits from Robot once (while the API still exposes them) into a config file, then schedules `check` to run every hour with whatever scheduler they like: a systemd timer, cron, or a serverless function. Each run fetches Usage from the Robot Webservice, compares it with each Monitored Address's Traffic Limits for the hourly, daily and monthly Limit Periods, and emails a Warning the first time a limit is crossed in a period. Helper commands list the account's Servers and their addresses, and print ready-to-paste config for addresses that aren't monitored yet.

It also serves as a demonstration to Hetzner: keep `POST /traffic` as it is, and the removed feature can live outside Robot.

## User Stories

1. As a Hetzner customer, I want to export my current Robot traffic limits into a config file, so that I keep them after Robot removes them.
2. As a customer, I want the export to include addresses that have warnings switched off, marked as disabled, so that the config lists everything I own.
3. As a customer, I want the export to carry over each address's hourly, daily and monthly limits with explicit units, so that I can read the config without knowing Robot's units.
4. As a customer, I want the export to print TOML to stdout, so that I can redirect it to a file or paste it wherever I keep config.
5. As a customer, I want to export only specific Servers' addresses, so that I can add one new Server's addresses to an existing config.
6. As a customer, I want to export only addresses missing from my config, so that I don't duplicate entries.
7. As a customer, I want the export to still work after 12 January 2027, leaving limits empty with a comment, so that I can still scaffold config for new addresses.
8. As a customer, I want to list all my Servers with number, name, product, datacentre, main IPv4 and IPv6 network, so that I can find the one I'm looking for.
9. As a customer, I want cancelled Servers shown with their end date, so that I remember they still use traffic until switched off.
10. As a customer, I want to list one Server's IPs and subnets by giving its number or name, so that I know what to put in the config.
11. As a customer, I want each listed address marked as monitored, disabled or not in config, so that I see at a glance what I still need to add.
12. As a script author, I want `--json` output on the list commands, so that I can process the results with other tools.
13. As a customer, I want a Warning when a Monitored Address's Usage in an hour goes over its hourly Traffic Limit, so that I notice sudden spikes.
14. As a customer, I want a Warning when Usage so far today goes over the daily Traffic Limit, as soon as it happens rather than after the day ends, so that I can react the same day.
15. As a customer, I want a Warning when Usage so far this month goes over the monthly Traffic Limit, as soon as it happens, so that I can react before the month ends.
16. As a customer, I want at most one Warning per address, Limit Period kind and period, so that a busy day doesn't flood my inbox.
17. As a customer, I want no "back to normal" message, so that I only get messages that need attention.
18. As a customer, I want hours, days and months to follow German local time like Robot does, so that Warnings line up with what Robot showed.
19. As a customer, I want each Warning email to name the address and its label, the Limit Period, the exact period (e.g. `2026-12-03 14:00–15:00`), Usage against Traffic Limit and the in/out split, so that I can judge it without opening Robot.
20. As a customer, I want daily and monthly Warnings to show the window so far (e.g. `2026-12-03 00:00–09:00`) and the Server's name, like Robot's emails did, so that they look familiar.
21. As a customer, I want a clear subject line like `[traffic] 192.0.2.11 over daily limit: 11.2 GB / 10 GB`, so that I can triage from the inbox.
22. As a customer, I want Warnings sent to a global list of recipients, so that my whole team is informed.
23. As a customer, I want to leave out any Limit Period for an address, so that I only get Warnings for the periods I care about.
24. As a customer, I want to disable an address without deleting its limits, so that I can switch it back on later.
25. As a customer, I want a dry-run mode that prints the Warnings instead of sending them, so that I can test my config safely.
26. As a customer, I want `check` to log addresses on my account that the config doesn't list, so that a new Server doesn't go unmonitored without my knowing.
27. As a systemd user, I want example service and timer files, so that I can set it up in minutes.
28. As a cron user, I want `check` to run once and exit, logging to stdout/stderr, so that it fits into a crontab.
29. As a serverless user, I want to pass the whole config through one environment variable, so that I don't need to mount a file.
30. As any user, I want Robot and SMTP passwords read only from environment variables, so that secrets stay out of config files and repositories.
31. As a user with persistent storage, I want to configure a state file, so that Warnings are never sent twice and missed hours are caught up.
32. As a user with a state file, I want `check` to catch up on all complete hours since the last successful run, at most 24 hours back, so that a few hours of downtime doesn't lose Warnings.
33. As a user without persistent storage, I want `check` to work without state by looking back over a fixed window that matches my schedule, so that I can run it serverless.
34. As any user, I want a failed run to exit non-zero, so that my scheduler can tell me.
35. As a user with a state file, I want one email after 3 failed runs in a row, so that a monitor that quietly stops working doesn't go unnoticed.
36. As any user, I want the daily total for yesterday checked once its last hour is in (e.g. at 00:10), so that crossings late in the day are still reported.
37. As any user, I want a run to stay far under the API's rate limit of 200 traffic requests per hour, so that it never gets blocked.
38. As a new user, I want to install it with `go install` or a prebuilt release binary, so that I don't need a build toolchain.
39. As a Hetzner engineer, I want a short, readable codebase, so that I can see this needs nothing more than the existing traffic endpoint.

## Implementation Decisions

- **Language and shape:** Go, one binary with four commands: `check [--dry-run] [--lookback <dur>]`, `export [--server <n|name>]… [--only-missing]`, `servers [--json]`, `addresses <server> [--json]`. It knows nothing about systemd; it runs once, logs to stdout/stderr and exits non-zero on failure.
- **Configuration:** TOML from a file (path via flag or environment variable) or the whole document in `HTW_CONFIG`. It holds the SMTP settings (minus password), recipients, optional state file path, and a flat list of Monitored Addresses: `address`, optional `label`, `enabled`, and optional `hourly`, `daily`, `monthly` limits written with units (`3000MB`, `50GB`). 1 GB = 1024 MB, matching Robot (confirmed from its emails). Secrets come from environment variables only: Robot user and password, SMTP password.
- **Modules:**
  - *Robot client:* Basic Auth against `https://robot-ws.your-server.de`. Lists Servers, IPs and subnets (including the deprecated `traffic_*` limit fields while they exist) and queries traffic. Hides the API's quirks from the rest of the code (see below).
  - *Usage evaluation:* given hour-by-hour Usage, the Traffic Limits and a time window, finds every Limit Period whose limit was first crossed within that window, and in which hour. This is the core and is shared by both state modes.
  - *State store:* an optional JSON file holding Warnings already sent, the last successful run, and the count of failed runs in a row. Entries older than about 2 months are removed.
  - *Notifier:* sends a Warning or failure email over SMTP. Kept behind a small interface so other channels can be added later.
  - *Warning content:* address, label, Server name (from `GET /server`, one call per run), Limit Period, the window so far (hourly: the hour; daily: midnight to the end of the crossing hour; monthly: the 1st to the end of the crossing hour), Usage against Traffic Limit and the in/out split.
  - *Commands:* wire the above together and format output (table by default, JSON with `--json`, TOML for `export`).
- **Traffic API facts the client must handle** (checked against the live API on 2026-12-03):
  - Times are Europe/Berlin local time with a UTC offset (`2026-12-03T00:00+0100`, `+0200` in summer).
  - `type=day` with `single_values=true` returns per-hour Usage keyed `"00"`…`"23"`; `"14"` means 14:00–15:00. Its `to` excludes the given hour, so a full day is `from=<d>T00`, `to=<d>T24`.
  - `type=month` with `single_values=true` returns per-day Usage keyed `"01"`…; its `to` includes the given day.
  - A query cannot cross a day boundary (`type=day`) or a month boundary (`type=month`); doing so returns 400 `INVALID_INPUT` with `invalid: ["to"]`.
  - Hours that haven't ended yet return `0` rather than being left out, so only hours that ended before "now" count as complete.
  - Addresses with no data are left out of the response. Subnet keys include the prefix (`2a01:…::/64`).
  - Values are GB with 4 decimals; each value has `in`, `out` and `sum`.
  - Many IPs and subnets fit in one request (`ip[]`, `subnet[]`). A run needs about 2–4 traffic requests (today's and possibly yesterday's hours; this and possibly last month's days), plus one `GET /ip` and one `GET /subnet` to find unlisted addresses.
  - Rate limits: `/traffic` 200 per hour; `/ip` and `/subnet` 5000 per hour; `/server` 200 per hour. 401 means bad credentials (and 3 failures block the source IP for 10 minutes); 403 `RATE_LIMIT_EXCEEDED` means rate limited.
  - In `/server`, a subnet's mask is a string; in `/subnet` it's a number.
- **When a Warning fires:** hourly: Usage of a complete hour > hourly limit. Daily: running total of today's complete hours first goes over the daily limit. Monthly: Usage of the month's earlier complete days plus today's complete hours first goes over the monthly limit. The Warning names the hour in which the crossing happened. Each is sent at most once per address, Limit Period kind and period. Monthly Warnings deliberately differ from Robot, which only counted finished days and checked once a day around 02:30: ours fire within the hour of the crossing.
- **State modes** (see ADR 0001): with a state file, the window is "since the last successful run", capped at 24 hours, and sent Warnings are recorded to avoid repeats. Without one, the window is `--lookback` (default 1 hour), with no memory between runs.
- **Failure handling:** any failed run exits non-zero. With a state file, an email is sent when 3 runs in a row have failed, and not again until a run succeeds.
- **Unlisted addresses:** `check` logs every IP or subnet the account has that the config doesn't list. It never sends a Warning about them.
- **Distribution:** `go install`, plus release binaries built with goreleaser. Example systemd service and timer in `contrib/`. MIT license. Public repository.

## Testing Decisions

- **One test seam: running a command.** Tests call the commands' entry point with three things swapped out: a fake Robot API (an HTTP server in the test replaying recorded JSON), a fixed clock, and a fake notifier that records what it would send. Tests check only what comes out: Warnings sent, stdout, exit code and state file contents.
- The Usage evaluation, Robot client and state store are tested only through that seam, so their insides can be rewritten freely.
- Recorded responses are based on the real ones from 2026-12-03, with made-up IPs. One recording reproduces a real monthly overrun: 23.23 GB against a 20 GB limit in November 2026.
- Scenarios to cover at minimum: an hourly crossing; a daily crossing mid-day; a daily crossing found at 00:10 in yesterday's last hour; a monthly crossing across the month boundary; no repeat Warning in the same period; catch-up after a 5-hour gap with a state file; the 24-hour catch-up cap; stateless mode with `--lookback`; incomplete hours returning 0; an address with no data in the response; a disabled address; a missing Limit Period; an unlisted address being logged; 401 and rate-limit errors exiting non-zero; the third failure in a row sending one email; the clock changes in March and October; `export` with `--server` and `--only-missing`; `export` after the limit fields are gone; `servers` showing a cancelled Server; `addresses` by number and by name, with the three markers; `--json` output.
- There is no existing code, so there's no earlier test code to follow; these tests set the pattern.

## Out of Scope

- A config editor (interactive or CLI). Listing and export cover adding addresses for now.
- Storing state in an S3-compatible bucket or other remote storage. The state store interface leaves room for it.
- A container image.
- Chat or push notifications (ntfy, Telegram, Slack, …). The notifier interface leaves room for them.
- Setting limits back into Robot. `POST /ip` and `POST /subnet` are being removed too.
- Hetzner Cloud servers. This covers Robot (dedicated) servers only.
- Scheduling. That's the job of systemd, cron or the serverless platform.

## Further Notes

- **Robot's behaviour, confirmed from 8 real Warning emails (2026-12-02/03) against API data:**
  - Limits count `sum` (in + out). Example: 11:00–12:00 on 2026-12-03 was reported as 3198.3424 MB = 3.1234 GB `sum` × 1024.
  - Robot converts GB to MB with × 1024, so 1 GB = 1024 MB.
  - Hourly and daily Warnings go out at :30 past the end of the hour. The daily Warning is sent for the first hour where the running total goes over the limit and shows the window so far, e.g. `Täglich: (00:00 - 09:00)`. This matches the "first crossed" rule in this spec.
  - Monthly Warnings use complete days only and are checked once a day at about 02:30. `192.0.2.11` went over 50 GB at 18:00–19:00 on 2026-12-02, but the Warning came at 02:30 on 2026-12-03 with 60.3331 GB = the sum of 1 and 2 December.
  - Robot's emails show the Server's name, not a label.
  - `192.0.2.10` went over its 20 GB monthly limit on 16 November (20.99 GB), so Robot should have sent a Warning around 17 November.
  - An audit of 24 Nov – 3 Dec 2026 with the rules in this spec (Robot-style for monthly) predicts exactly the Warnings that were received for 2 and 3 December, and none for `.123`, `.124` or the subnet (whose warnings are off). This makes the real data from those days a good acceptance test: `check` should reproduce the received emails, apart from the deliberately earlier monthly Warning.
- **Clocks going back in October:** with `to=…T23` the API returned 23 hour keys for 2026-10-25, which has 25 hours. The query excluded the last hour, so it's unknown whether the repeated 02:00 is merged or dropped. Accept whatever the API reports; it affects about one hour per year.
- **Data delay:** at 15:43 local time, hour 14:00–15:00 was already there. Running at about :10 past the hour is the suggestion, but it hasn't been verified whether an hour's numbers can still change after first appearing.
- **Hetzner note:** once `check` runs on real data, draft a short note to Hetzner with a link to the repository.
- **When Robot publishes an hour (measured 3 Dec 2026):** the 21:00–22:00 data appeared between 22:11 and 22:13, all at once, and did not change afterwards; before that the hour read 0. Earlier, at 17:09, 16:00–17:00 still read 0 although it was later 3268 MB (over the limit). A run at :10 would therefore miss crossings for good. `check` only looks at hours that ended at least `--delay` (default 30m) ago, and the state file resumes from where the last window ended; the docs recommend running at :40. Only one arrival was timed, so the 30-minute margin is deliberately generous.
