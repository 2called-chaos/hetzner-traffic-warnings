# 08: Release packaging and docs

**What to build:** Someone else can install and run it. A README covering install (`go install`, release binaries), the config with an example, the environment variables, the two state modes, and scheduling with a systemd timer, cron and a serverless platform. An example systemd service and timer (running hourly at about :10 with `EnvironmentFile=`) in `contrib/`. goreleaser config for release binaries. MIT license.

**Blocked by:** 07

**Status:** ready-for-agent

- [ ] README explains install, config, environment variables, Limit Export, state modes and the three ways to schedule
- [ ] README states the differences from Robot: monthly Warnings fire sooner; 1 GB = 1024 MB
- [ ] Example systemd service and timer work as written
- [ ] goreleaser builds Linux (amd64, arm64) and macOS binaries
- [ ] MIT license file
