# 06: Sending Warnings by email

**What to build:** Without `--dry-run`, `check` emails each Warning over SMTP to the configured list of recipients. The email shows the address, its label, the Server's name, the Limit Period, the window so far, Usage against Traffic Limit and the in/out split. The subject reads like `[traffic] 192.0.2.11 over daily limit: 11.2 GB / 10 GB`. The sending sits behind a small notifier interface so other channels can be added later.

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] SMTP host, port, TLS mode, sender and recipients come from the config; the SMTP password only from an environment variable
- [ ] Subject and body contain everything listed above; the body shows MB for hourly and daily and GB for monthly, matching Robot; the subject uses GB for readability
- [ ] The Server name comes from one `GET /server` call per run, and only when there is a Warning to send
- [ ] A failure to send exits non-zero and says which Warnings were not sent
- [ ] Tests check what the recording notifier received; one optional test against a local SMTP test server
