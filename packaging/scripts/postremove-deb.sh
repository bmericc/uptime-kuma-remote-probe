#!/bin/sh
# deb postrm. remove keeps config and state (Debian policy); purge deletes them and the account.
set -e
[ -d /run/systemd/system ] && systemctl daemon-reload 2>/dev/null || true
if [ "$1" = "purge" ]; then
    rm -rf /var/lib/uptime-kuma-remote-probe /etc/uptime-kuma-remote-probe
    if getent passwd uptime-kuma-remote-probe >/dev/null 2>&1; then userdel uptime-kuma-remote-probe 2>/dev/null || true; fi
    if getent group uptime-kuma-remote-probe >/dev/null 2>&1; then groupdel uptime-kuma-remote-probe 2>/dev/null || true; fi
fi
exit 0
