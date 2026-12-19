#!/bin/sh
# rpm %preun. $1=0 final removal, $1=1 upgrade.
set -e
if [ "$1" = "0" ] && [ -d /run/systemd/system ]; then
    systemctl stop kuma-probe 2>/dev/null || true
    systemctl disable kuma-probe 2>/dev/null || true
fi
exit 0
