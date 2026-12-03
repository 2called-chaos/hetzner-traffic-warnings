# Optional state file, with a stateless lookback fallback

The tool must run under systemd timers, cron and serverless platforms, and the last often have no persistent filesystem. So state (which Warnings were already sent, when the last successful run was, how many runs failed in a row) is optional: if a state file path is configured, `check` uses it to resume from the last successful run (capped at 24 hours) and to never send a Warning twice. Without one, `check` looks back over a fixed `--lookback` window that should match the schedule, and sends a Warning when Usage first crossed the Traffic Limit inside that window.

## Considered Options

- **State file only**: simplest, but it rules out serverless.
- **Pluggable storage (file, S3-compatible bucket)**: most portable, but more code than needed now. It can still be added later as another storage option.
- **Stateless only**: portable, but duplicate Warnings when runs overlap and lost Warnings when a gap is longer than the window.

## Consequences

Both modes share the core logic, "find the hour in which the running Usage first went over the limit"; the state file only narrows the window and removes duplicates. In stateless mode the "email after 3 failed runs in a row" alert is not possible, so it relies on the scheduler noticing the non-zero exit code.
