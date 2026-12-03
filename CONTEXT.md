# Hetzner Traffic Warnings

Self-hosted replacement for Hetzner Robot's "Traffic Limit Reporting", which Hetzner removes on 12 January 2027. It watches the traffic of a customer's IPs and subnets and sends a warning when a configured limit is exceeded.

## Language

**Monitored Address**:
A single IP or a subnet whose traffic is watched. IPv6 is always a subnet (e.g. a /64).
_Avoid_: host, server, target

**Server**:
A Hetzner dedicated server, identified by its server number. It has Monitored Addresses assigned to it, but limits belong to the address, not the Server.
_Avoid_: host, machine, box

**Limit Period**:
The window a limit applies to: hourly, daily or monthly (calendar month). Hours, days and months follow German local time (Europe/Berlin, CET/CEST), as Hetzner reports them.
_Avoid_: interval, timeframe

**Traffic Limit**:
The maximum traffic a Monitored Address may use within one Limit Period before a Warning is sent. Counted against the `sum` of in and out traffic, with 1 GB = 1024 MB as in Robot.
_Avoid_: quota, threshold, cap

**Usage**:
The traffic a Monitored Address has used so far in the current Limit Period, as reported by Hetzner.
_Avoid_: consumption, volume

**Warning**:
A notification that a Monitored Address's Usage has gone over its Traffic Limit. Sent at most once per Monitored Address, Limit Period kind and period instance, as soon as the limit is crossed.
_Avoid_: alert, alarm, report

**Limit Export**:
The one-time copy of the limits currently set in Robot into this project's config, which is the only source of limits from then on.
_Avoid_: sync, import
