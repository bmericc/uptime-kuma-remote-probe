#!/bin/sh
# deb prerm. Stop/disable on remove|purge, not on upgrade.
set -e
case "$1" in
remove|purge|deconfigure)
    if [ -d /run/systemd/system ]; then
        systemctl stop uptime-kuma-remote-probe 2>/dev/null || true
        systemctl disable uptime-kuma-remote-probe 2>/dev/null || true
    fi
    ;;
esac
exit 0
