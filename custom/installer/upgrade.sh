#!/usr/bin/env bash
# A package must already be verified by quick_start.sh or the local administrator.
# For the personal distribution only, never adopt an existing upstream instance.
set -euo pipefail
umask 077
export PATH=/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID == 0 && -d /run/systemd/system ]] || { echo "Requires root and systemd" >&2; exit 1; }
cd "$(dirname "$0")"
exec 9>/run/1panel-custom-upgrade.lock
flock -n 9 || { echo 'Another upgrade is in progress' >&2; exit 1; }
lib=/usr/local/lib/1panel-custom
bin=/usr/local/bin
ctl=$bin/1pctl
[[ -f $lib/source.json && -s $lib/release.pub && -f $ctl ]] || { echo "This command requires the personal distribution."; exit 1; }
base=$(sed -n 's/^BASE_DIR=//p' "$ctl")
[[ $base =~ ^/[[:alnum:]_./-]+$ && $base != *..* ]] || exit 1
panel="$base/1panel"
[[ -s $panel/db/core.db && -s $panel/secret/server.key ]] || exit 1
for dest in "$lib" "$lib/edge" "$lib/personal" "$panel" "$panel/db" "$panel/secret" "$panel/personal" "$panel/custom-backups"; do
    [[ ! -L $dest ]] || { echo 'Unexpected symbolic link in installation. Aborting.' >&2; exit 1; }
done
backup="$panel/custom-backups"
install -d -m 0700 "$backup"
trial=$(mktemp -d "$backup/$(date -u +%Y%m%dT%H%M%SZ)-XXXXXXXX")
last="$backup/latest"
previous=-
if [[ -f $last ]]; then previous=$(cat "$last"); fi
case "${1:-}" in
    --rollback)
        [[ $previous =~ ^[0-9]{8}T[0-9]{6}Z-[A-Za-z0-9]{8}$ && -s $backup/$previous/complete ]] || { echo 'No validated backup' >&2; exit 1; }
        ;;
    '')
        sha256sum -c --quiet FILES.sha256
        cmp -s release.pub "$lib/release.pub" || { echo 'Unexpected release signing key' >&2; exit 1; }
        [[ -s 1panel-core && -s 1panel-agent && -s source.json && -s edge/serve.mjs && -s personal/1panel-personal ]] || exit 1
        ;;
    *) echo 'Usage: bash upgrade.sh [--rollback]'; exit 2 ;;
esac
personal=0
if systemctl is-active --quiet 1panel-personal; then personal=1; fi
edge=0
if systemctl is-active --quiet 1panel-edge; then edge=1; fi
stop_panel() {
    systemctl stop 1panel-core 1panel-agent
    if ((edge)); then systemctl stop 1panel-edge; fi
    if ((personal)); then systemctl stop 1panel-personal; fi
}
start_panel() {
    systemctl daemon-reload || return 1
    systemctl restart 1panel-agent 1panel-core || return 1
    if ((edge)); then systemctl restart 1panel-edge || return 1; fi
    if ((personal)); then systemctl restart 1panel-personal || return 1; fi
}
check_panel() {
    local port addr
    read -r port addr < <(python3 -I - "$panel/db/core.db" <<'PY'
import sqlite3,sys
with sqlite3.connect(sys.argv[1]) as db:
    prefs=dict(db.execute("select key,value from settings where key in ('ServerPort','BindAddress')"))
    address=prefs.get('BindAddress') or '127.0.0.1'
    if address=='0.0.0.0': address='127.0.0.1'
    if address=='::': address='::1'
    if ':' in address: address='['+address+']'
    print(int(prefs['ServerPort']),address)
PY
    ) || return 1
    for _ in {1..50}; do
        if systemctl is-active --quiet 1panel-core && systemctl is-active --quiet 1panel-agent &&
           [[ -S /etc/1panel/agent.sock ]] &&
           curl --noproxy '*' --silent --insecure --max-time 3 --output /dev/null "https://$addr:$port/"; then
            # The health request contains no credentials. Compare the certificate to local disk
            # so existing DNS-only certificates and locally trusted certificates both work.
            local actual expected
            actual=$(timeout 6 openssl s_client -connect "$addr:$port" </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256) || continue
            expected=$(openssl x509 -in "$panel/secret/server.crt" -noout -fingerprint -sha256) || return 1
            [[ $expected == "$actual" ]] || return 1
            if ((personal)); then
                "$lib/personal/1panel-personal" status >/dev/null 2>&1 || { sleep 2; continue; }
            fi
            if ((edge)); then
                curl --noproxy '*' -fsS --unix-socket /run/1panel-edge/control.sock --max-time 4 \
                    -H 'Content-Type: application/json' -d '{"op":"status","input":{}}' http://local/run 2>/dev/null |
                    python3 -I -c 'import json,sys; s=json.load(sys.stdin); sys.exit(0 if s["state"]=="running" or (not s["desired"] and s["state"] in ("empty","stopped")) else 1)' || { sleep 2; continue; }
            fi
            return 0
        fi
        sleep 2
    done
    return 1
}
snapshot() {
    cp -a "$bin/1panel-core" "$bin/1panel-agent" "$ctl" "$lib" "$panel/db" "$panel/secret" "$trial/"
    if [[ -d /var/lib/private/1panel-personal ]]; then cp -a /var/lib/private/1panel-personal "$trial/personal-state"; fi
    if [[ -f /etc/systemd/system/1panel-personal.service ]]; then cp -a /etc/systemd/system/1panel-personal.service "$trial/"; fi
    if [[ -d $panel/personal ]]; then cp -a "$panel/personal" "$trial/operations"; fi
    if [[ -d /var/lib/private/1panel-edge ]]; then cp -a /var/lib/private/1panel-edge "$trial/edge-state"; fi
    if [[ -f /etc/systemd/system/1panel-edge.service ]]; then cp -a /etc/systemd/system/1panel-edge.service "$trial/"; fi
    printf '%s\n' "$(date -u)" > "$trial/complete"
}
# Use a sibling for atomic renames across different mount points. Preserve
# displaced data with private permissions; the old version is already in the snapshot.
restore_dir() {
    local from=$1 target=$2 old
    old=$(mktemp -d "$(dirname "$target")/.panel-rollback-XXXXXXXX")
    if [[ -d "$target" ]]; then
        mv -- "$target" "$old/prior"
    fi
    cp -a -- "$from" "$target"
}
restore() {
    local src=$1
    [[ -s $src/complete ]] || return 1
    cp -a "$src/1panel-core" "$src/1panel-agent" "$src/1pctl" "$bin/"
    restore_dir "$src/1panel-custom" "$lib"
    restore_dir "$src/db" "$panel/db"
    restore_dir "$src/secret" "$panel/secret"
    if [[ -d $src/operations ]]; then restore_dir "$src/operations" "$panel/personal"; fi
    if [[ -d $src/personal-state ]]; then restore_dir "$src/personal-state" /var/lib/private/1panel-personal; fi
    if [[ -s $src/1panel-personal.service ]]; then cp -a "$src/1panel-personal.service" /etc/systemd/system/; fi
    if [[ -d $src/edge-state ]]; then restore_dir "$src/edge-state" /var/lib/private/1panel-edge; fi
    if [[ -s $src/1panel-edge.service ]]; then cp -a "$src/1panel-edge.service" /etc/systemd/system/; fi
}
recover() {
    local rc=$?
    trap - EXIT
    if [[ $rc != 0 ]]; then
        echo "Upgrade interrupted. Restoring $trial" >&2
        if [[ -s $trial/complete ]]; then
            stop_panel
            restore "$trial"
        fi
        start_panel && check_panel || echo 'Recovery needs attention. Check the local backup and systemd logs.' >&2
    fi
    exit "$rc"
}
command -v python3 >/dev/null
check_panel || { echo 'Current services are not healthy. No changes made.' >&2; exit 1; }
trap recover EXIT
stop_panel
snapshot
if [[ ${1:-} == --rollback ]]; then
    restore "$backup/$previous"
else
    install -m 0755 1panel-core 1panel-agent "$bin/"
    install -d -m 0755 "$lib/personal"
    install -m 0755 personal/1panel-personal personal/control.sh "$lib/personal/"
    install -m 0644 personal/1panel-personal.service "$lib/personal/"
    if [[ -f /etc/systemd/system/1panel-personal.service ]]; then
        install -m 0644 personal/1panel-personal.service /etc/systemd/system/
    fi
    # Do not carry retired modules from an earlier version into the new tree.
    displaced=$(mktemp -d "$lib/.old-edge-XXXXXXXX")
    mv "$lib/edge" "$displaced/edge"
    cp -r edge "$lib/"
    chown -R root:root "$lib/edge"
    chmod -R u=rwX,go=rX "$lib/edge"
    # Keep the old copy in the private upgrade snapshot, outside the live program.
    mv "$displaced" "$trial/displaced-edge"
    install -m 0644 source.json kvm.sha256 "$lib/"
    install -m 0755 upgrade.sh "$lib/upgrade.sh"
    if [[ -f /etc/systemd/system/1panel-edge.service ]]; then install -m 0644 edge/1panel-edge.service /etc/systemd/system/; fi
    python3 -I - "$ctl" <<'PY'
import sys
from pathlib import Path
ctl=Path(sys.argv[1])
keys={'BASE_DIR','ORIGINAL_PORT','ORIGINAL_ENTRANCE','ORIGINAL_USERNAME','ORIGINAL_PASSWORD','LANGUAGE','PANEL_EDITION'}
settings={line.split('=',1)[0]:line for line in ctl.read_text().splitlines() if line.split('=',1)[0] in keys}
if settings.keys()!=keys:raise SystemExit('Incompatible 1pctl')
lines=[settings.get(line.split('=',1)[0],line) for line in Path('1pctl').read_text().splitlines()]
ctl.write_text('\n'.join(lines)+'\n')
PY
fi
start_panel
check_panel || { echo 'Post-upgrade check failed' >&2; exit 1; }
printf '%s\n' "${trial##*/}" > "$trial/pointer"
mv "$trial/pointer" "$last"
trap - EXIT
echo "HTTPS and local services are ready. Backup stored in $trial"
