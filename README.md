# hetzner-traffic-warnings

**AI disclosure: This line is the only line written by a human**

Hetzner Robot's **Traffic Limit Reporting** emails you when an IP or subnet of
a dedicated server goes over an hourly, daily or monthly traffic limit. Hetzner
removes the feature on **12 January 2027**. This small command-line tool does
the same job from outside Robot, using the Robot Webservice's traffic data.

- Hourly, daily and monthly limits per IP and per subnet, as in Robot.
- One email per crossed limit, in the hour the limit is crossed.
- Imports your current limits from Robot (while Robot still has them).
- Runs once and exits: schedule it with a systemd timer, cron, or any
  scheduler that can run a binary or container every hour.

## Differences from Robot

- **Monthly Warnings come sooner.** Robot checked monthly limits once a day
  around 02:30, using finished days only. This tool warns within the hour the
  monthly limit is crossed.
- **Emails show the window so far.** Daily and monthly Warnings show the
  period from its start to the end of the hour the limit was crossed, e.g.
  `2026-12-03 00:00–09:00`, like Robot's daily emails did.
- Otherwise it follows Robot: limits count incoming plus outgoing traffic,
  **1 GB = 1024 MB**, times are Europe/Berlin (CET/CEST), and each limit warns
  at most once per hour, day or month.

## Install

Download a release binary for Linux or macOS (amd64, arm64) from the
[releases page](https://github.com/2called-chaos/hetzner-traffic-warnings/releases),
or build it with Go:

```sh
go install github.com/2called-chaos/hetzner-traffic-warnings/cmd/hetzner-traffic-warnings@latest
```

## Quick start

1. **Create a webservice user** in Robot: *Settings → Web service and app
   settings*. Put its credentials in the environment:

   ```sh
   export HETZNER_ROBOT_USER='#ws+XXXXXXXX'
   export HETZNER_ROBOT_PASSWORD='...'
   ```

   Robot blocks your IP for 10 minutes after 3 failed logins, so check them
   with a harmless command first:

   ```sh
   hetzner-traffic-warnings servers
   ```

2. **Export your limits** into a config file. Robot still reports the limits
   you set until 12 January 2027; after that, `export` lists the addresses and
   you fill in the limits yourself.

   ```sh
   hetzner-traffic-warnings export > config.toml
   ```

   Addresses whose warnings are switched off in Robot are exported with
   `enabled = false`.

3. **Add email settings**: uncomment and fill in the `[smtp]` block at the top
   of `config.toml` (for a local mail server, see
   [Sending through a local mail server](#sending-through-a-local-mail-server)).
   If it has a `username`, put the SMTP password in the environment:

   ```sh
   export HTW_SMTP_PASSWORD='...'
   ```

   Then send yourself a test email:

   ```sh
   hetzner-traffic-warnings --config config.toml test-email
   ```

4. **Try it** without sending anything:

   ```sh
   hetzner-traffic-warnings check --config config.toml --dry-run --lookback 24h
   ```

   It prints the Warnings of the last 24 hours. Compare them with the emails
   Robot sent you.

5. **Schedule it** hourly; see [Scheduling](#scheduling).

## Commands

| Command | What it does |
| --- | --- |
| `check [--dry-run] [--lookback 1h]` | Finds limits crossed since the last run and emails a Warning for each. `--dry-run` prints them instead and changes nothing. |
| `servers [--json]` | Lists your servers with their main IPv4 and IPv6 net. |
| `addresses <server> [--json]` | Lists a server's IPs and subnets (by number or name) and whether the config monitors them. |
| `export [--server <n\|name>]... [--only-missing]` | Prints config for your addresses with Robot's limits. `--only-missing` prints only addresses not yet in the config, ready to append. |
| `test-email` | Sends one test email through the config's `[smtp]` settings. |
| `version` | Prints the version. |

`check` also notes on stderr every address on the account that the config
doesn't list, so a new server doesn't go unwatched. Add them with
`export --only-missing >> config.toml`.

## Configuration

The config is TOML. Every command reads it from `--config <path>`, given
before or after the command, else from the file
named by `$HTW_CONFIG_FILE`, else from the whole document in `$HTW_CONFIG`
(handy where there are no files). See
[contrib/config.example.toml](contrib/config.example.toml):

```toml
# Optional, see "State" below. Top-level keys go before any [table].
state_file = "/var/lib/hetzner-traffic-warnings/state.json"

[smtp]
host     = "smtp.example.com"
port     = 587                      # default: 587 for starttls, 465 for tls, 25 for none
tls      = "starttls"               # starttls (default), tls or none
username = "traffic@example.com"    # leave out if the server needs no login
from     = "Traffic Warnings <traffic@example.com>"
to       = ["ops@example.com"]

[[address]]
address = "192.0.2.10"              # an IP, or a subnet such as "2001:db8::/64"
label   = "web-1 public"            # optional, shown in Warnings
enabled = true                      # default true; false keeps it listed but silent
hourly  = "3000MB"                  # each limit is optional
daily   = "10000MB"
monthly = "50GB"
```

Sizes take `MB`, `GB` or `TB` (1 GB = 1024 MB). Unknown keys are an error, so a
typo doesn't silently drop a limit.

### Sending through a local mail server

If the machine already sends mail, for example cron's, through a local
Postfix or similar, point `[smtp]` at it. It needs no login, and TLS doesn't
matter for a connection that stays on the machine:

```toml
[smtp]
host = "localhost"
port = 25
tls  = "none"
from = "root@your-server.example"   # e.g. the address cron's mails come from
to   = ["you@example.com"]
```

The tool speaks SMTP; it doesn't run the `sendmail` program. Postfix accepts
local SMTP by default (`postconf mynetworks` includes `127.0.0.0/8`). Check it
with `test-email`.

### Environment variables

Secrets are only ever read from the environment, never from the config.

| Variable | Purpose |
| --- | --- |
| `HETZNER_ROBOT_USER`, `HETZNER_ROBOT_PASSWORD` | Robot webservice user. |
| `HTW_SMTP_PASSWORD` | SMTP password, needed when `[smtp]` has a `username`. |
| `HTW_CONFIG_FILE` | Path of the config file. |
| `HTW_CONFIG` | The whole config as a value, instead of a file. |

## State

`check` works in one of two modes.

**With a state file** (`state_file` in the config), it remembers which Warnings
it sent and when it last ran successfully. Each run covers every hour since the
last successful run, at most 24 hours back, so a few missed runs lose nothing,
and no Warning is ever sent twice. After 3 failed runs in a row it sends one
email saying so, and none again until a run succeeds. The file is small JSON;
if it gets damaged, `check` stops with an error instead of starting over.

**Without a state file**, `check` looks back a fixed `--lookback` (default
`1h`) and warns about limits crossed in that window. Match it to your schedule:
too short loses Warnings, too long repeats them. Failures only show as a
non-zero exit code, so let your scheduler alert on that.

## Scheduling

Run `check` once an hour. Every failure exits non-zero.

**Run it at about 40 minutes past the hour.** Robot publishes an hour's
traffic some minutes after the hour ends (about 12 minutes when measured);
until then the hour reads as 0. So `check` only looks at hours that ended at
least 30 minutes ago (`--delay 30m`). Run at :40 and it covers the hour that
ended 40 minutes earlier, about when Robot used to send its emails (:30). Run
earlier in the hour and Warnings arrive an hour later; nothing is lost. With
`--lookback` (stateless), the window is shifted back by the same delay.

**systemd**: [contrib/systemd](contrib/systemd) has a service and a timer. The
service runs as a throwaway user with its state in
`/var/lib/hetzner-traffic-warnings`, the config in
`/etc/hetzner-traffic-warnings/config.toml` and the secrets in
`/etc/hetzner-traffic-warnings/env`; the install steps are in the service
file. Check a run with `journalctl -u hetzner-traffic-warnings`.

**cron**: [contrib/cron/hetzner-traffic-warnings](contrib/cron/hetzner-traffic-warnings)
is an `/etc/cron.d` entry. Use a state file if the machine has a disk.

**Serverless or containers**: anything that can run the binary on a schedule
works. Put the config in `$HTW_CONFIG` and the secrets in the platform's
secret store. Without a persistent disk, run stateless with `--lookback`
equal to the interval (`--lookback 1h` for hourly).

## API usage

A normal hourly run makes 3–4 Robot requests: the account's IPs and subnets,
one traffic query for today, one for this month's earlier days (only when a
monthly limit is set), and the server list (only when there is a Warning to
send). A 24-hour catch-up adds one more traffic query. Robot allows 200
traffic queries per hour.

## Releasing

Push a version tag and GitHub Actions does the rest: it runs the tests, builds
the binaries with [GoReleaser](https://goreleaser.com) and publishes them as a
GitHub Release.

```sh
git tag v1.0.0
git push origin v1.0.0
```

The tag also gives `go install …@latest` its version number.

## License

MIT, see [LICENSE](LICENSE).
