#!/bin/sh
# rpm %post. $1=1 install, $1=2 upgrade. Idempotent.
set -e
chown root:root /etc/kuma-probe/credentials.env 2>/dev/null || true
chmod 0600 /etc/kuma-probe/credentials.env 2>/dev/null || true
install -d -m 0750 -o kuma-probe -g kuma-probe /var/lib/kuma-probe
if [ -d /run/systemd/system ]; then
    systemctl daemon-reload || true
    if [ "$1" = "2" ] && systemctl is-active --quiet kuma-probe; then
        systemctl restart kuma-probe || true
    fi
fi
if [ "$1" = "1" ]; then
    echo "kuma-probe installed. Edit /etc/kuma-probe/config.yaml and /etc/kuma-probe/credentials.env, then:"
    echo "  sudo systemctl enable --now kuma-probe"
fi
exit 0
