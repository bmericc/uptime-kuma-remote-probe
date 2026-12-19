#!/bin/sh
# rpm %postun. Config is %config(noreplace) so it is kept as .rpmsave when modified; the
# service account and state directory are retained (RPM convention).
set -e
[ -d /run/systemd/system ] && systemctl daemon-reload 2>/dev/null || true
exit 0
