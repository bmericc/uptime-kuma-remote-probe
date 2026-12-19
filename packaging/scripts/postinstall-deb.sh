#!/bin/sh
# deb postinst. $1=configure, $2=previous version (empty on first install). Idempotent.
set -e
chown root:root /etc/uptime-kuma-remote-probe/credentials.env 2>/dev/null || true
chmod 0600 /etc/uptime-kuma-remote-probe/credentials.env 2>/dev/null || true
install -d -m 0750 -o uptime-kuma-remote-probe -g uptime-kuma-remote-probe /var/lib/uptime-kuma-remote-probe
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
    if [ -n "$2" ] && systemctl is-active --quiet uptime-kuma-remote-probe; then
        # upgrade of a running service: restart onto the new binary
        systemctl restart uptime-kuma-remote-probe || true
    fi
fi
if [ -z "$2" ]; then
    echo "uptime-kuma-remote-probe installed. Edit /etc/uptime-kuma-remote-probe/config.yaml and /etc/uptime-kuma-remote-probe/credentials.env, then:"
    echo "  sudo systemctl enable --now uptime-kuma-remote-probe"
fi
exit 0
