#!/bin/sh
# deb postinst. $1=configure, $2=previous version (empty on first install). Idempotent.
set -e
chown root:root /etc/kuma-probe/credentials.env 2>/dev/null || true
chmod 0600 /etc/kuma-probe/credentials.env 2>/dev/null || true
install -d -m 0750 -o kuma-probe -g kuma-probe /var/lib/kuma-probe
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
    if [ -n "$2" ] && systemctl is-active --quiet kuma-probe; then
        # upgrade of a running service: restart onto the new binary
        systemctl restart kuma-probe || true
    fi
fi
if [ -z "$2" ]; then
    echo "kuma-probe installed. Edit /etc/kuma-probe/config.yaml and /etc/kuma-probe/credentials.env, then:"
    echo "  sudo systemctl enable --now kuma-probe"
fi
exit 0
