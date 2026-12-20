# Uptime Kuma Remote Probe

<p align="center">
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/ci.yml"><img src="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/codeql.yml"><img src="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/codeql.yml/badge.svg" alt="CodeQL"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/bmericc/uptime-kuma-remote-probe"><img src="https://api.scorecard.dev/projects/github.com/bmericc/uptime-kuma-remote-probe/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/actions/workflows/release.yml"><img src="https://img.shields.io/github/actions/workflow/status/bmericc/uptime-kuma-remote-probe/release.yml?label=release&logo=github" alt="Release workflow"></a>
  <a href="https://github.com/bmericc/uptime-kuma-remote-probe/releases/latest"><img src="https://img.shields.io/github/v/release/bmericc/uptime-kuma-remote-probe" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white" alt="Go 1.27"></a>
  <a href="https://github.com/louislam/uptime-kuma"><img src="https://img.shields.io/badge/Uptime%20Kuma-1.x%20%7C%202.x%20tested-5CDD8B" alt="Uptime Kuma 1.x and 2.x tested"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0-blue" alt="GPL-3.0"></a>
  <a href="https://github.com/sponsors/bmericc"><img src="https://img.shields.io/badge/sponsor-%E2%9D%A4-ea4aaa?logo=githubsponsors" alt="Sponsor"></a>
</p>

**English** | [Türkçe](BENIOKU.md)

The binary, packages and service are named `uptime-kuma-remote-probe`.

A lightweight **remote probe for [Uptime Kuma](https://github.com/louislam/uptime-kuma)**, written in Go.
One static binary + a systemd service. No .NET, no Docker, no database.

Run one probe per network location ("POP"). Each probe logs in to your central Kuma, reads **Push monitors tagged with its own name**, runs the checks locally and reports the results back through Kuma's Push API. Adding a target never requires touching the agent: you create/edit a monitor in the Kuma panel.

```
        POP ankara-pop01                          central Uptime Kuma
   ┌───────────────────────────┐   Socket.IO (outbound, login + monitor list)
   │ uptime-kuma-remote-probe  │ ──────────────────────────────────────────▶
   │ http/tcp/icmp/dns/tls     │   GET /api/push/<token>?status&msg&ping (outbound)
   └───────────────────────────┘ ──────────────────────────────────────────▶
```

**The probe connects to Kuma; Kuma never connects to the probe.** Nothing listens on the POP, so probes work behind NAT/firewalls — outbound HTTPS to Kuma is all they need.

> Project status: v0.1.2. Not affiliated with Uptime Kuma.
>
> Naming: v0.1.0 used the short name `kuma-probe` for the binary, packages, service and directories. From **v0.1.1** everything is called `uptime-kuma-remote-probe` (v0.1.0 stays published, unchanged). The two packages conflict; remove `kuma-probe` before installing the new one.

## Check types

| `Type` tag | What it does | Latency reported to Kuma (`ping`, **milliseconds**) |
|---|---|---|
| `Http` | method, expected status codes, optional keyword match, redirects limited | time to complete the request |
| `Tcp` | TCP connect to `Address:Port` | connect time |
| `Ping` | ICMP echo × `Count` (default 3), IPv4/IPv6 | average RTT; **packet loss is written into the message** (`packet loss 33% (2/3)`) because Kuma's Push API has no loss field |
| `Dns` | lookup with selectable resolver and record type (A, AAAA, CNAME, MX, NS, TXT), optional expected value | lookup time |
| `Certificate` | TLS handshake + certificate days-left check | handshake time (days left in the message) |

TLS verification is **on by default**; it is only disabled per monitor with `IgnoreSSL=True`. There is no shell-command check and no remote code execution.

## Kuma panel: monitors and tags

Create a monitor of type **Push** for every check, then add tags. Tag **names are case-insensitive**; the contract is compatible with the reference project (see [Attribution](#attribution)).

| Tag | Required | Example | Meaning |
|---|---|---|---|
| `Probe` | yes | `ankara-pop01` | must equal `probe.name` in the agent's config |
| `Type` | yes | `Http` | `Http`, `Tcp`, `Ping`, `Dns`, `Certificate` |
| `Address` | yes | `https://example.com` | URL for Http, host/IP otherwise |
| `Port` | Tcp | `22` | |
| `Method` | no | `GET` | Http method (default GET) |
| `Keyword` | no | `OK` | Http: body must contain it |
| `ExpectedStatus` | no | `200-299,301` | Http (default `200-299`) |
| `IgnoreSSL` | no | `True` | skip certificate verification (default `False`) |
| `CertificateExpiration` | no | `14` | Certificate: minimum days left (default 7) |
| `IPVersion` | no | `4` / `6` | force address family |
| `Timeout` | no | `5` | seconds, per check |
| `Count`, `MaxLoss` | no | `5`, `20` | Ping: packets; tolerated loss in % (default: up if any reply) |
| `Resolver`, `RecordType`, `Expect` | no | `1.1.1.1`, `MX`, `mail.` | Dns |

Examples

* HTTP: `Probe=ankara-pop01`, `Type=Http`, `Address=https://example.com`, `Keyword=Example Domain`
* TCP: `Probe=ankara-pop01`, `Type=Tcp`, `Address=10.0.0.5`, `Port=5432`
* ICMP: `Probe=izmir-pop02`, `Type=Ping`, `Address=192.0.2.1`, `Count=5`
* DNS: `Probe=izmir-pop02`, `Type=Dns`, `Address=example.com`, `Resolver=1.1.1.1`, `RecordType=A`, `Expect=93.184`
* TLS: `Probe=ankara-pop01`, `Type=Certificate`, `Address=example.com`, `CertificateExpiration=14`

The check interval is the Push monitor's own **Heartbeat Interval**; the probe runs each check every `interval - min(interval/10, 10s)` (54 s for 60 s) so a heartbeat never lands outside Kuma's window. Kuma marks a Push monitor *down* when no heartbeat arrives within that interval, so a dead POP or a lost network turns monitors red by itself.

### Several POPs

**Create one monitor per POP.** Never put two `Probe` tags with different values on one monitor: the probe refuses such an ambiguous monitor (it would be updated by two POPs). Running two agents with the *same* `probe.name` cannot be detected without central coordination — don't do it.

## Behaviour and guarantees

* **Sync**: the monitor list is received at login and live updates (add/edit/pause/resume/delete) are applied; the full list is also re-requested every `sync_interval` (needed for Kuma 1.x, which does not push tag edits).
* **Kuma unreachable**: the last valid configuration keeps running (also across restarts, via `/var/lib/uptime-kuma-remote-probe/state.json`, mode 0600 because it contains Push tokens). Reconnects use exponential backoff (1 s → 5 min) with jitter.
* **No stale data**: results are pushed the moment they are measured. A failed push is dropped, never queued or replayed.
* **Fail-safe**: if Kuma has been unreachable longer than `cache.max_age` (default 24 h) all checks stop, so Kuma's push timeout marks the monitors down.
* **Tokens are never logged** (error messages are redacted).
* Graceful shutdown on SIGTERM/SIGINT; worker limit `max_concurrent_checks`.

## Supported Uptime Kuma versions

The Socket.IO management channel is an **internal, undocumented, unstable API** of Uptime Kuma (not an official API). It can change in any Kuma release. Only versions that passed the real-instance integration suite are listed as supported.

| Kuma | Status | Evidence |
|---|---|---|
| 1.23.17 | **verified** | integration suite against `louislam/uptime-kuma:1.23.17`: login, monitor list, two POPs, runtime add, pause, resume, delete, ping unit (ms), tag refresh |
| 2.5.13 | **verified** | same suite on `louislam/uptime-kuma:2.5.13` + reconnect-after-Kuma-restart test + systemd-packaged run |
| 2.5.9 | **works in production** | live instance with 3 POPs in daily use; the integration suite was not run against it separately |
| 3.0.0-beta.4 | **not supported** | first-run setup/login over the Socket.IO channel did not work as in 1.x/2.x (the reference project uses a different, HTTP-cookie based login for "V3"); not implemented/verified |
| other 1.x/2.x | untested | likely to work, not claimed |

**Authentication limits:** the probe uses Kuma's username/password login. **Accounts with 2FA are not supported** (use a dedicated user without 2FA; the probe reports `tokenRequired` clearly). The session is re-established by logging in again after any disconnect; there is no long-lived token. Failed logins are retried no more than every 30 s so Kuma's login rate limiter is not triggered. No security control is bypassed.

## Install (Debian/Ubuntu, Fedora/RHEL)

```sh
sudo apt install ./uptime-kuma-remote-probe_0.1.2_amd64.deb
# or
sudo dnf install ./uptime-kuma-remote-probe-0.1.2-1.x86_64.rpm

sudoedit /etc/uptime-kuma-remote-probe/config.yaml       # kuma.url, kuma.username, probe.name
sudoedit /etc/uptime-kuma-remote-probe/credentials.env   # KUMA_PASSWORD=...
sudo systemctl enable --now uptime-kuma-remote-probe
journalctl -u uptime-kuma-remote-probe -f
```

Packages (attached to each GitHub release together with `SHA256SUMS`):

| Format | Architectures | File names |
|---|---|---|
| DEB | amd64, arm64, armhf (ARMv7) | `uptime-kuma-remote-probe_<ver>_amd64.deb`, `_arm64.deb`, `_armhf.deb` |
| RPM | x86_64, aarch64 | `uptime-kuma-remote-probe-<ver>-1.x86_64.rpm`, `.aarch64.rpm` |

No `armv7hl` RPM is shipped: it could not be verified on a target distribution. The packages are **unsigned** (verify with `SHA256SUMS`); `dnf install ./file.rpm` works, raw `rpm -i` on rpm 6 needs `--nosignature`.

Installed files: `/usr/bin/uptime-kuma-remote-probe`, `/etc/uptime-kuma-remote-probe/config.yaml`, `/etc/uptime-kuma-remote-probe/credentials.env` (0600, empty), `/usr/lib/systemd/system/uptime-kuma-remote-probe.service`, `/var/lib/uptime-kuma-remote-probe/`. A dedicated, login-less `uptime-kuma-remote-probe` system user is created; the service never runs as root. A fresh install **does not start the service**; the unit refuses to start until `--check-config` passes.

CLI: `uptime-kuma-remote-probe --config <file> | --check-config | --version`.

### Upgrade / remove

* Upgrade: install the new package; your config and credentials are kept and a running service is restarted.
* Remove: service stopped and disabled; config and state are kept (Debian) / saved as `.rpmsave` when modified (RPM).
* `apt purge uptime-kuma-remote-probe` additionally deletes `/etc/uptime-kuma-remote-probe`, `/var/lib/uptime-kuma-remote-probe` and the service user. RPM keeps the service user (RPM convention).

### Hardening

`NoNewPrivileges`, `ProtectSystem=strict`, `ProtectHome`, `PrivateTmp/Devices`, kernel/cgroup/clock protections, `SystemCallFilter=@system-service`, only `CAP_NET_RAW` (for ICMP) as ambient and bounding capability, writable only `/var/lib/uptime-kuma-remote-probe`. `systemd-analyze security` rates the unit 1.8 OK.

### Network safety (SSRF)

A compromised Kuma account could point probes at internal targets. The `security:` section limits what checks may connect to, enforced **at connect time on the resolved address** (so redirects and DNS rebinding are covered): `blocked_cidrs` (default: cloud metadata `169.254.0.0/16`, `fd00:ec2::254/128`, `100.100.100.200/32`, link-local `fe80::/10`), optional `allowed_cidrs` allow-list, `allow_private_networks` (default **true** because POPs normally monitor their own LAN — set `false` for internet-only POPs), `max_redirects`, `max_response_bytes`. Environment proxies are ignored for checks. Give the Kuma account used by the probe the least privilege you can.

## Configuration

See [`packaging/config.yaml`](packaging/config.yaml). Secrets only via `credentials.env` (`KUMA_PASSWORD`). No real credentials are shipped.

## Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `systemctl start` fails immediately | `uptime-kuma-remote-probe --check-config` says what is wrong (empty `KUMA_PASSWORD`, bad URL, ...) |
| `Kuma login refused` | wrong credentials, or the account has 2FA (unsupported) |
| `connected to Kuma` but `running=0` | no active Push monitor carries `Probe=<your probe.name>` (tag names/values must match; one monitor per POP) |
| Ping monitor always down, `cannot open ICMP socket` | outside the package unit: grant `CAP_NET_RAW` or set `net.ipv4.ping_group_range` |
| Monitor down with `blocked by security policy` | target is inside `blocked_cidrs`/outside `allowed_cidrs`, or private and `allow_private_networks: false` |
| `Kuma unreachable longer than cache.max_age` | by design: checks stopped so Kuma marks the POP down |
| Occasional `No heartbeat in the time window` | releases before v0.1.2 scheduled the next check after the previous one finished (period = interval + check time); upgrade to v0.1.2 |
| Debug | `log.level: debug`, `journalctl -u uptime-kuma-remote-probe -f` |

## Testing — what was actually run

* Unit tests (config, tags, scheduler, cache, SSRF guard, HTTP/TCP/DNS/TLS/ICMP, Push URL encoding, backoff) with `-race`.
* Integration tests against **real Uptime Kuma instances** (see table above), two simultaneous POPs, runtime add/pause/resume/delete, Kuma restart + reconnect (Kuma 2.5.13).
* Package lifecycle tests (`packaging/test/pkgtest.sh`: metadata, permissions, install, service user, upgrade keeps config, idempotent reinstall, remove, purge) in disposable containers: Debian 12 (arm64 native, amd64 emulated), Ubuntu 24.04 (arm64), Fedora 45 (aarch64), Rocky Linux 9.9 (aarch64).
* Systemd functional test (`packaging/test/systemd-test.sh`): the real `.deb` installed on Debian 12 in a privileged **container** running systemd (not a full VM): no start on fresh install, refusal to start with unfilled config, runs as `uptime-kuma-remote-probe` with only `CAP_NET_RAW`, ICMP + HTTP monitors went UP in Kuma 2.5.13, `state.json` written 0600.
* CI repeats this on GitHub runners (x86_64 and arm64) for every push.

**Not tested / limitations:** `armhf` DEB is installed and running on a real ARMv7 device but has no automated test; x86_64 RPM is built and tested in CI, not locally; no full-VM systemd test; Kuma 3.0.0-beta is unsupported; packages are unsigned; no SBOM / metrics endpoint / SIGHUP reload yet.

## Releasing

Push a tag `vMAJOR.MINOR.PATCH` (or SemVer prerelease like `v0.2.0-rc.1`). `release.yml` validates the tag (invalid tags fail with an error), runs tests, builds all 5 packages with GoReleaser, checks metadata and `uptime-kuma-remote-probe --version`, writes `SHA256SUMS`, and only then publishes the GitHub Release (drafted first, published after all assets are verified). A published release is never replaced.

## License

Licensed under the [GNU General Public License v3.0 or later](LICENSE) (GPL-3.0-or-later). Contributions are accepted under the same license.

## Attribution

The tag contract (`Probe`, `Type`, `Address`, `Port`, `Method`, `Keyword`, `CertificateExpiration`, `IgnoreSSL`) was designed for compatibility with [zimbres/UptimeKumaRemoteProbe](https://github.com/zimbres/UptimeKumaRemoteProbe) (MIT License, © 2025 zimbres; reviewed at commit `7318bebc7da0ee8acf6b17fcc605889580d9eefd`). This is an independent Go implementation written from scratch: no source, history, binaries or configuration of that project were copied. Thanks also to [Uptime Kuma](https://github.com/louislam/uptime-kuma) (MIT).
