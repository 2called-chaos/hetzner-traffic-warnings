# 02: Config loading and `addresses` command

**What to build:** The customer can write a config of Monitored Addresses and see which of a Server's addresses it covers. The TOML config is read from a file (path from a flag or environment variable) or from the whole document in `HTW_CONFIG`. It holds a flat list of Monitored Addresses (`address`, optional `label`, `enabled`, optional `hourly`, `daily`, `monthly` limits written with units). `addresses <server>` takes a Server number or name and lists its IPs and subnets, marking each as monitored, disabled or not in config.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Config loads from a file given by flag, from a file given by environment variable, and from `HTW_CONFIG`
- [ ] Limits are written with units (`3000MB`, `50GB`); 1 GB = 1024 MB; a missing Limit Period means no limit for it
- [ ] Invalid config (bad unit, duplicate address, unknown key) gives a clear error and exits non-zero
- [ ] `addresses` accepts a Server number or name; an unknown one gives a clear error
- [ ] Each address (IPs and subnets, with prefix) is marked monitored, disabled or not in config
- [ ] `--json` prints machine-readable output
- [ ] The config has no place for secrets
