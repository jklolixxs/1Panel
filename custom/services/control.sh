#!/usr/bin/env bash
set -euo pipefail
export PATH=/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
umask 077
[[ $EUID == 0 && -d /run/systemd/system ]] || { echo 'Requires Linux root and systemd.' >&2; exit 1; }
dir=/usr/local/lib/1panel-custom/personal
bin=$dir/1panel-personal
draft=/etc/1panel/personal.json
active=/etc/1panel/personal.active.json
unit=1panel-personal.service
ready() {
    for _ in {1..45}; do
        if "$bin" status > /dev/null 2>&1; then return 0; fi
        sleep 1
    done
    return 1
}
case "${1:-}" in
    enable|reload)
        exec 9>/run/1panel-custom-upgrade.lock
        flock -n 9 || { echo 'An upgrade is in progress.' >&2; exit 1; }
        if [[ ! -f $draft ]]; then
            printf '%s\n' '{"listen":"","peers":[],"gateways":[]}' > "$draft"
        fi
        [[ ! -L $draft && -f $draft ]] || exit 1
        chmod 0600 "$draft"
        "$bin" check
        install -d -m 0700 /var/lib/1panel-export
        install -m 0644 "$dir/$unit" "/etc/systemd/system/$unit"
        systemctl daemon-reload
        if [[ -f $active ]]; then cp -p "$active" "$active.bak"; fi
        install -m 0600 "$draft" "$active.new"
        mv "$active.new" "$active"
        systemctl reset-failed "$unit" 2>/dev/null || :
        if systemctl restart "$unit" && ready; then
            systemctl enable "$unit"
            echo "Ready. Edit $draft and run 1pctl personal reload to apply."
        else
            systemctl stop "$unit" || :
            if [[ -s $active.bak ]]; then
                mv "$active.bak" "$active"
                systemctl reset-failed "$unit" || :
                systemctl start "$unit" && ready && echo 'Previous configuration restored.' >&2
            fi
            echo 'Could not start services. Check journalctl -u 1panel-personal.' >&2
            exit 1
        fi
        ;;
    disable)
        systemctl disable --now "$unit"
        ;;
    id|publish|unpublish|status)
        exec "$bin" "$1"
        ;;
    *)
        echo 'Usage: 1pctl personal enable | reload | disable | id | status | publish | unpublish'
        exit 2
        ;;
esac
