# 08: Release packaging and docs

**What to build:** Someone else can install and run it. A README covering install (`go install`, release binaries), the config with an example, the environment variables, the two state modes, and scheduling with a systemd timer, cron and a serverless platform. An example systemd service and timer (running hourly at about :10 with `EnvironmentFile=`) in `contrib/`. goreleaser config for release binaries. MIT license.

**Blocked by:** 07

**Status:** ready-for-agent

- [x] README explains install, config, environment variables, Limit Export, state modes and the three ways to schedule
- [x] README states the differences from Robot: monthly Warnings fire sooner; 1 GB = 1024 MB
- [x] Example systemd service and timer work as written
- [x] goreleaser builds Linux (amd64, arm64) and macOS binaries
- [x] MIT license file

## Comments

- Done on branch `08-release`, on top of 07. Module path is `github.com/2called-chaos/hetzner-traffic-warnings`.
- Added: README, MIT LICENSE, `.goreleaser.yaml` (v2; linux and darwin, amd64 and arm64, CGO off, version via ldflags), `version` command (falls back to the module version for `go install …@vX.Y.Z`), `contrib/systemd` (oneshot service with DynamicUser, StateDirectory, EnvironmentFile and hardening; timer at :40, Persistent), `contrib/cron`, `contrib/config.example.toml` (a test keeps it valid). SIGTERM now cancels a run cleanly.
- Found while writing the scheduling docs: Robot publishes an hour about 12 minutes after it ends, and it reads 0 before that, so the planned :10 schedule would have lost Warnings. Added `check --delay` (default 30m): only hours that ended at least that long ago count; the state file now stores where the covered window ended (`next_from`) instead of the run's start. Docs and examples run at :40. Tests moved their clocks from :10 to :40 (same windows) and a new test replays the real late-arriving 16:00–17:00 hour.
- Not verified here: goreleaser itself (not installed; the four targets were cross-compiled by hand with the same flags), and the systemd units on a real systemd (`systemd-analyze verify` needs Linux).
