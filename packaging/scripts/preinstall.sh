#!/bin/sh
# Shared by deb (preinst) and rpm (%pre): create the dedicated service account. Idempotent.
set -e
if ! getent group kuma-probe >/dev/null 2>&1; then
    groupadd --system kuma-probe
fi
if ! getent passwd kuma-probe >/dev/null 2>&1; then
    nologin=/usr/sbin/nologin
    [ -x "$nologin" ] || nologin=/sbin/nologin
    useradd --system --gid kuma-probe --no-create-home --home-dir /var/lib/kuma-probe \
        --shell "$nologin" --comment "Uptime Kuma remote probe" kuma-probe
fi
exit 0
