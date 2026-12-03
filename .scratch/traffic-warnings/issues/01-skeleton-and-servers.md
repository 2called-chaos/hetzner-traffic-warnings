# 01: Skeleton and `servers` command

**What to build:** A Go CLI that can list the customer's Servers. `servers` prints a table of every Server: number, name, product, datacentre, main IPv4 and IPv6 network, and for cancelled Servers the date they end. `--json` prints the same as JSON. This ticket also sets up the foundation the other tickets build on: the command layout, a Robot client using Basic Auth with the Robot user and password from environment variables, and the single test seam from the spec: a command run with a fake Robot API, a fixed clock and a recording notifier swapped in.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] `servers` lists every Server with number, name, product, datacentre, main IPv4 and IPv6 network
- [ ] Cancelled Servers are shown with their end date
- [ ] `--json` prints machine-readable output
- [ ] The Robot user and password are read only from environment variables; a missing one gives a clear error
- [ ] 401 says the credentials are wrong (and that Robot blocks the IP after 3 failed logins); 403 `RATE_LIMIT_EXCEEDED` says the run was rate-limited; both exit non-zero
- [ ] Tests run the command against a fake Robot API, with the fixed clock and the recording notifier available, and check only stdout, stderr and exit code
- [ ] Recordings are based on real responses, with made-up IPs and names
