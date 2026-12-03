# 06: Sending Warnings by email

**What to build:** Without `--dry-run`, `check` emails each Warning over SMTP to the configured list of recipients. The email shows the address, its label, the Server's name, the Limit Period, the window so far, Usage against Traffic Limit and the in/out split. The subject reads like `[traffic] 192.0.2.11 over daily limit: 11.2 GB / 10 GB`. The sending sits behind a small notifier interface so other channels can be added later.

**Blocked by:** 04

**Status:** ready-for-agent

- [x] SMTP host, port, TLS mode, sender and recipients come from the config; the SMTP password only from an environment variable
- [x] Subject and body contain everything listed above; the body shows MB for hourly and daily and GB for monthly, matching Robot; the subject uses GB for readability
- [x] The Server name comes from one `GET /server` call per run, and only when there is a Warning to send
- [x] A failure to send exits non-zero and says which Warnings were not sent
- [x] Tests check what the recording notifier received; one optional test against a local SMTP test server

## Comments

- Done on branch `06-email-sending`, on top of 05. Config gains an optional `[smtp]` table (`host`, `port`, `tls` = starttls|tls|none, `username`, `from`, `to`); port defaults by TLS mode (587/465/25). The password comes only from `$HTW_SMTP_PASSWORD`. `check` without `--dry-run` refuses to start without `[smtp]`; `--dry-run` doesn't need it.
- `internal/notify.SMTP` implements `app.Notifier` with net/smtp: implicit TLS or STARTTLS (required when chosen, not opportunistic), AUTH PLAIN (net/smtp refuses it unencrypted except on localhost), one email per Warning to all recipients, quoted-printable UTF-8 body, `Auto-Submitted: auto-generated`.
- Subject: `[traffic] 192.0.2.11 over daily limit: 27.23 GB / 9.77 GB` (2 decimals; limits converted with 1024, so 10000 MB shows as 9.77 GB). Body: address, label (if any), Server `name (#number)`, period with window ("(so far)" for daily/monthly), Traffic with in/out in Robot's units, limit, and the time zone.
- Server names: one `GET /server` (new `robot.ServerNames`, no cancellation lookups), only when there is a Warning to send; address → server comes from the `/ip` and `/subnet` call `check` already makes. If `/server` fails, the Warnings go out without names and stderr says so.
- A failed send doesn't stop the others; the run exits 1 listing each unsent Warning with its error, after "sent N of M".
- `export` now prints a commented `[smtp]` template (not with `--only-missing`); a test uncomments it and runs `check` with it.
- Not yet tried against a real mail server.
