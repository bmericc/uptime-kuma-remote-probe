#!/bin/sh
# deb postrm. remove keeps config and state (Debian policy); purge deletes them and the account.
set -e
[ -d /run/systemd/system ] && systemctl daemon-reload 2>/dev/null || true
if [ "$1" = "purge" ]; then
    rm -rf /var/lib/kuma-probe /etc/kuma-probe
    if getent passwd kuma-probe >/dev/null 2>&1; then userdel kuma-probe 2>/dev/null || true; fi
    if getent group kuma-probe >/dev/null 2>&1; then groupdel kuma-probe 2>/dev/null || true; fi
fi
exit 0
