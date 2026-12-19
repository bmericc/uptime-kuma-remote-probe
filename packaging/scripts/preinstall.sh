#!/bin/sh
# Shared by deb (preinst) and rpm (%pre): create the dedicated service account. Idempotent.
set -e
if ! getent group uptime-kuma-remote-probe >/dev/null 2>&1; then
    groupadd --system uptime-kuma-remote-probe
fi
if ! getent passwd uptime-kuma-remote-probe >/dev/null 2>&1; then
    nologin=/usr/sbin/nologin
    [ -x "$nologin" ] || nologin=/sbin/nologin
    useradd --system --gid uptime-kuma-remote-probe --no-create-home --home-dir /var/lib/uptime-kuma-remote-probe \
        --shell "$nologin" --comment "Uptime Kuma remote probe" uptime-kuma-remote-probe
fi
exit 0
