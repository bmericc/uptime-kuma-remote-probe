#!/bin/sh
# Package lifecycle test, run INSIDE a disposable container (never on a real host).
# usage: pkgtest.sh deb|rpm <old-package> <new-package>
# Checks: metadata, contents/permissions, clean install, service account, config preservation
# on upgrade, remove (config kept), purge (deb) / erase (rpm), idempotent re-install.
set -eu
fmt=$1; old=$2; new=$3
fail() { echo "FAIL: $*" >&2; exit 1; }
ok()   { echo "ok: $*"; }

if [ "$fmt" = deb ]; then
    inst() { dpkg -i "$@" >/dev/null; }
    rm_pkg() { dpkg -r kuma-probe >/dev/null; }
    purge_pkg() { dpkg -P kuma-probe >/dev/null; }
    meta() { dpkg-deb -I "$1" | sed 's/^ *//' ; }
    arch_of() { dpkg-deb -f "$1" Architecture; }
    ver_of() { dpkg-deb -f "$1" Version; }
    contents() { dpkg-deb -c "$1"; }
    installed() { dpkg-query -W -f='${Status}' kuma-probe 2>/dev/null | grep -q ' installed$'; }
else
    inst() { dnf install -y -q "$@" >/dev/null; }
    rm_pkg() { rpm -e kuma-probe; }
    purge_pkg() { rpm -e kuma-probe; }
    meta() { rpm -qpi "$1"; }
    arch_of() { rpm -qp --qf '%{ARCH}' "$1"; }
    ver_of() { rpm -qp --qf '%{VERSION}' "$1"; }
    contents() { rpm -qplv "$1"; }
    installed() { rpm -q kuma-probe >/dev/null 2>&1; }
fi

echo "== metadata"
a=$(arch_of "$new"); echo "architecture: $a  version: $(ver_of "$new")"
case "$fmt:$a" in
    deb:amd64|deb:arm64|deb:armhf|rpm:x86_64|rpm:aarch64) ok "arch $a" ;;
    *) fail "unexpected architecture $a" ;;
esac
C=$(contents "$new")
echo "$C" | grep -q 'usr/bin/kuma-probe' || fail "binary missing"
echo "$C" | grep -q 'usr/lib/systemd/system/kuma-probe.service' || fail "unit missing"
echo "$C" | grep -q 'etc/kuma-probe/config.yaml' || fail "config missing"
echo "$C" | grep -q 'etc/kuma-probe/credentials.env' || fail "credentials missing"
echo "$C" | grep -E 'credentials.env' | grep -q -- '-rw-------' || fail "credentials.env must be 0600"
ok "contents"
meta "$new" | grep -qi 'GPL-3.0' && ok "license metadata" || echo "note: license not shown by metadata viewer"

echo "== clean install (old)"
inst "$old"
installed || fail "not installed"
getent passwd kuma-probe >/dev/null || fail "service user missing"
shell=$(getent passwd kuma-probe | cut -d: -f7)
case "$shell" in */nologin|*/false) ok "login-less user ($shell)" ;; *) fail "user has shell $shell" ;; esac
[ "$(id -u kuma-probe)" -ne 0 ] || fail "service user is uid 0"
[ "$(stat -c %a /etc/kuma-probe/credentials.env)" = 600 ] || fail "credentials.env mode"
[ "$(stat -c %U:%G /var/lib/kuma-probe)" = kuma-probe:kuma-probe ] || fail "state dir owner"
[ "$(stat -c %a /var/lib/kuma-probe)" = 750 ] || fail "state dir mode"
/usr/bin/kuma-probe --version | grep -q '^kuma-probe v' || fail "--version"
ok "install: $(/usr/bin/kuma-probe --version)"
# service must NOT be started/enabled by a fresh install
if [ -d /run/systemd/system ]; then
    systemctl is-active --quiet kuma-probe && fail "service started on fresh install"
    systemctl is-enabled --quiet kuma-probe 2>/dev/null && fail "service enabled on fresh install"
    ok "fresh install does not start the service"
fi

echo "== upgrade preserves local config"
echo "# LOCAL-EDIT" >> /etc/kuma-probe/config.yaml
echo "KUMA_PASSWORD=local-secret" > /etc/kuma-probe/credentials.env
inst "$new"
grep -q LOCAL-EDIT /etc/kuma-probe/config.yaml || fail "config.yaml overwritten on upgrade"
grep -q local-secret /etc/kuma-probe/credentials.env || fail "credentials.env overwritten on upgrade"
[ "$(stat -c %a /etc/kuma-probe/credentials.env)" = 600 ] || fail "credentials.env mode after upgrade"
ok "upgrade kept config + credentials"

echo "== idempotent re-install"
if [ "$fmt" = deb ]; then dpkg -i "$new" >/dev/null; else dnf reinstall -y -q "$new" >/dev/null; fi
grep -q LOCAL-EDIT /etc/kuma-probe/config.yaml || fail "config lost on reinstall"
ok "re-install"

echo "== remove"
rm_pkg
installed && fail "still installed"
[ ! -e /usr/bin/kuma-probe ] || fail "binary left behind"
if [ "$fmt" = deb ]; then
    [ -f /etc/kuma-probe/config.yaml ] || fail "remove must keep config (Debian policy)"
    ok "remove keeps config"
    echo "== purge"
    purge_pkg
    [ ! -e /etc/kuma-probe ] || fail "purge left /etc/kuma-probe"
    [ ! -e /var/lib/kuma-probe ] || fail "purge left state dir"
    getent passwd kuma-probe >/dev/null && fail "purge left user"
    ok "purge removes config, state and user"
else
    [ -f /etc/kuma-probe/config.yaml.rpmsave ] || [ -f /etc/kuma-probe/config.yaml ] || fail "modified config must survive as .rpmsave"
    ok "erase keeps modified config (.rpmsave)"
fi
echo "ALL PACKAGE TESTS PASSED ($fmt, $a)"
