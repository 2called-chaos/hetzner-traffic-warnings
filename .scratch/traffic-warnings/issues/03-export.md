# 03: `export` command (Limit Export)

**What to build:** The customer can copy their current Robot limits into the config. `export` prints ready-to-paste TOML for the account's IPs and subnets, filled with Robot's current `traffic_hourly` (MB), `traffic_daily` (MB) and `traffic_monthly` (GB) values. Addresses with warnings switched off are included as disabled. `--server <n|name>` (repeatable) limits the output to those Servers; `--only-missing` leaves out addresses already in the config. After 12 January 2027, when Robot no longer returns these fields, the limits are left empty with a comment.

**Blocked by:** 02

**Status:** ready-for-agent

- [x] Output is valid TOML that loads with the config loader from 02 without changes
- [x] Limits carry over with explicit units; `traffic_warnings=false` becomes `enabled = false`
- [x] Subnets are exported with their prefix
- [x] `--server` (by number or name, repeatable) filters by Server
- [x] `--only-missing` leaves out addresses already in the config
- [x] When the limit fields are missing from the API response, the address is exported with a comment and no limits instead of failing

## Comments

- Done on branch `03-export` (stacked on 02). Output is grouped per Server with a `# Server <number> <name>` comment. A Robot limit of 0 is treated as "no limit" and left out. After the cut-off each address is exported as enabled, with commented example limits. Checked live: the export matches the limits in Robot's IP tab exactly and loads back without changes.
