# 03: `export` command (Limit Export)

**What to build:** The customer can copy their current Robot limits into the config. `export` prints ready-to-paste TOML for the account's IPs and subnets, filled with Robot's current `traffic_hourly` (MB), `traffic_daily` (MB) and `traffic_monthly` (GB) values. Addresses with warnings switched off are included as disabled. `--server <n|name>` (repeatable) limits the output to those Servers; `--only-missing` leaves out addresses already in the config. After 12 January 2027, when Robot no longer returns these fields, the limits are left empty with a comment.

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] Output is valid TOML that loads with the config loader from 02 without changes
- [ ] Limits carry over with explicit units; `traffic_warnings=false` becomes `enabled = false`
- [ ] Subnets are exported with their prefix
- [ ] `--server` (by number or name, repeatable) filters by Server
- [ ] `--only-missing` leaves out addresses already in the config
- [ ] When the limit fields are missing from the API response, the address is exported with a comment and no limits instead of failing
