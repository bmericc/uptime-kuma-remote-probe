#!/bin/sh
# Functional systemd test inside a disposable PRIVILEGED container (never on a real host).
# usage (from the repo root): packaging/test/systemd-test.sh <deb-file> <kuma-url-reachable-from-container> <user> <password-file>
# The container installs the package, starts the hardened unit and the caller observes the probe from the Kuma side.
set -eu
deb=$1; kuma=$2; user=$3; pwfile=$4
name=kp-systemd-test
docker rm -f $name >/dev/null 2>&1 || true
docker run -d --name $name --privileged --cgroupns=host -v /sys/fs/cgroup:/sys/fs/cgroup:rw \
    -v "$(dirname "$deb"):/pkg:ro" --add-host host.docker.internal:host-gateway debian:12 \
    sh -c 'apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq systemd systemd-sysv iputils-ping >/dev/null && exec /lib/systemd/systemd' >/dev/null
echo "waiting for systemd..."
for i in $(seq 1 90); do
    docker exec $name systemctl is-system-running 2>/dev/null | grep -qE 'running|degraded' && break
    sleep 2
done
docker exec $name systemctl is-system-running || true
docker exec $name sh -c "dpkg -i /pkg/$(basename "$deb")"
# 1. fresh install must NOT have started the unit, and an unfilled config must refuse to start
docker exec $name systemctl is-active kuma-probe && { echo "FAIL: started on fresh install"; exit 1; } || echo "ok: not started on fresh install"
docker exec $name systemctl start kuma-probe 2>&1 | tail -2 || true
docker exec $name systemctl is-active kuma-probe && { echo "FAIL: started with unfilled config"; exit 1; } || echo "ok: refuses to start with unfilled config"
# 2. fill in config + credentials
docker exec $name sh -c "sed -i 's|url: https://uptime.example.com|url: $kuma|; s|username: remote-probe|username: $user|; s|name: change-me-pop01|name: pop-sd|' /etc/kuma-probe/config.yaml && printf 'KUMA_PASSWORD=%s\n' '$(cat "$pwfile")' > /etc/kuma-probe/credentials.env && chmod 0600 /etc/kuma-probe/credentials.env"
docker exec $name systemctl stop kuma-probe
docker exec $name sh -c 'set -a; . /etc/kuma-probe/credentials.env; /usr/bin/kuma-probe --check-config --config /etc/kuma-probe/config.yaml'
docker exec $name systemctl enable --now kuma-probe
sleep 5
docker exec $name systemctl is-active kuma-probe
# 3. hardening facts
pid=$(docker exec $name systemctl show -p MainPID --value kuma-probe)
docker exec $name sh -c "grep -E '^(Uid|NoNewPrivs|CapEff|CapBnd):' /proc/$pid/status"
[ "$(docker exec $name sh -c "awk '/^Uid:/{print \$2}' /proc/$pid/status")" = "$(docker exec $name id -u kuma-probe)" ] && echo "ok: runs as kuma-probe (not root)" || { echo "FAIL: wrong user"; exit 1; }
docker exec $name sh -c "grep -q '^CapEff:.0000000000002000' /proc/$pid/status" && echo "ok: only CAP_NET_RAW effective" || { echo "FAIL: capabilities"; exit 1; }
docker exec $name sh -c "grep -q '^NoNewPrivs:.1' /proc/$pid/status" && echo "ok: NoNewPrivileges" || { echo "FAIL: NoNewPrivs"; exit 1; }
docker exec $name systemd-analyze security kuma-probe --no-pager 2>/dev/null | tail -2 || true
echo "service running; observe from Kuma, then run: docker exec $name sh -c 'ls -l /var/lib/kuma-probe; journalctl -u kuma-probe --no-pager | tail -15'"
