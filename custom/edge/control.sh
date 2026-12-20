#!/usr/bin/env bash
# The only authorization path. Running the ordinary installer never starts these services.
set -euo pipefail
umask 077
test "$(id -u)" = 0 || { echo 'Use sudo 1pctl edge ...' >&2; exit 1; }
cd /usr/local/lib/1panel-custom/edge
case "${1:-}" in
    install-deps)
        if [[ -n "${2:-}" ]]; then
            [[ $2 == /* ]] || { echo "Supply an absolute directory" >&2; exit 1; }
            packages=$2
        else
            packages=/var/cache/1panel-edge
            python3 -I tools/deps.py fetch "$packages"
        fi
        python3 -I tools/deps.py install "$packages"
        ;;
    enable)
        test -d /run/systemd/system || { echo 'Requires systemd' >&2; exit 1; }
        for program in /usr/local/lib/1panel-edge-runtime/bin/node /usr/local/openresty/nginx/sbin/nginx /usr/local/bin/xray; do
            if [[ ! -x $program || ! -f $program || -L $program || $(stat -c %u "$program") != 0 ]]; then
                echo "Missing or untrusted $program. See 1pctl edge install-deps." >&2
                exit 1
            fi
            p=$program
            while [[ $p != / ]]; do
                [[ ! -L $p && $(stat -c %u "$p") == 0 && $((8#$(stat -c %a "$p") & 022)) == 0 ]] || exit 1
                p=${p%/*}; p=${p:-/}
            done
        done
        if systemctl is-active --quiet 1panel-edge.service; then
            echo 'Already running'
            exit 0
        fi
        port=$(sed -n 's/^ORIGINAL_PORT=//p' /usr/local/bin/1pctl)
        [[ $port =~ ^[0-9]{1,5}$ ]] || exit 1
        install -d -m 0700 /etc/1panel
        auth=$(openssl rand -hex 12)
        tmp=$(mktemp /etc/1panel/edge.XXXXXXXX)
        printf 'EDGE_AUTH=%s\nPANEL_PORT=%s\n' "$auth" "$port" > "$tmp"
        mv -- "$tmp" /etc/1panel/edge.env
        install -m 0644 1panel-edge.service /etc/systemd/system/1panel-edge.service
        systemctl daemon-reload
        systemctl enable --now 1panel-edge.service
        for _ in {1..25}; do
            if [[ -S /run/1panel-edge/control.sock ]] && systemctl is-active --quiet 1panel-edge.service; then
                echo "已授权，请打开 网站 → Xray 联动。首次保存后需单独启动。"
                exit 0
            fi
            sleep 1
        done
        echo 'See journalctl -u 1panel-edge' >&2
        exit 1
        ;;
    disable)
        systemctl disable --now 1panel-edge.service
        rm -f /etc/1panel/edge.env
        echo "已撤销联动授权，配置和历史版本已保留。"
        ;;
    status) systemctl --no-pager status 1panel-edge.service ;;
    *) echo 'Usage: sudo 1pctl edge install-deps [absolute-package-dir] | enable | disable | status'; exit 2 ;;
esac
