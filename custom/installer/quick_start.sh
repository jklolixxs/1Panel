#!/usr/bin/env bash
# Downloads one signed release. The same reviewed script can be reused for later releases.
set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
umask 077

fail() { printf '1Panel: %s\n' "$*" >&2; exit 1; }
usage() {
    cat <<'HELP'
全新安装    sudo bash 1panel-personal.sh --lang zh
升级检查    sudo bash 1panel-personal.sh --upgrade --check
执行升级    sudo bash 1panel-personal.sh --upgrade
校验下载    bash 1panel-personal.sh --verify

只支持 Linux x86_64。默认基础目录 /opt，可在安装时指定 --install-dir /绝对路径。
升级个人版到当前最新签名发行版，并支持列出的旧版迁移。请先独立备份。--check 不会替换程序。
HELP
}

mode=install
lang=${PANEL_LANG:-zh}
base_dir=${PANEL_INSTALL_DIR:-/opt}
install_args=()
while (($#)); do
    case $1 in
        -h|--help) usage; exit 0 ;;
        --upgrade) [[ $mode == install || $mode == check ]] || fail "请只指定一个操作。"
                   if [[ $mode == install ]]; then mode=upgrade; fi ;;
        --check) [[ $mode == install || $mode == upgrade ]] || fail "请只指定一个操作。"; mode=check ;;
        --verify) [[ $mode == install ]] || fail "请只指定一个操作。"; mode=verify ;;
        --lang) lang=${2:?缺少语言}; shift ;;
        --lang=*) lang=${1#*=} ;;
        --install-dir) base_dir=${2:?缺少安装目录}; install_args+=("--install-dir" "$base_dir"); shift ;;
        --install-dir=*) base_dir=${1#*=}; install_args+=("$1") ;;
        -y|--non-interactive|--port=*|--entrance=*|--username=*|--install-docker=*|--docker-mode=*)
            install_args+=("$1") ;;
        --port|--entrance|--username|--install-docker|--docker-mode)
            install_args+=("$1" "${2:?缺少参数值}"); shift ;;
        *) usage >&2; fail "无法识别参数。请通过 PANEL_PASSWORD 传入预设密码。" ;;
    esac
    shift
done
if [[ $mode != install && ${#install_args[@]} != 0 ]]; then
    fail "请勿在升级或校验时指定安装参数。"
fi

[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]] || fail "需要 Linux x86_64。"
for tool in curl tar gzip sha256sum openssl awk mktemp; do
    command -v "$tool" >/dev/null || fail "缺少工具 $tool。"
done
if [[ $mode != verify ]]; then
    (( EUID == 0 )) || fail "请用 sudo 或 root 执行。"
    command -v flock >/dev/null || fail "请先安装 util-linux。"
    exec 9>/run/1panel-xray-installer.lock
    flock -n 9 || fail "已有安装或升级在执行。"
fi

check_empty() {
    [[ $base_dir =~ ^/[a-zA-Z0-9_./+-]+$ && $base_dir != *'/../'* && $base_dir != */.. ]] ||
        fail "请指定不含空格和特殊字符的绝对基础目录。"
    for item in 1panel 1pctl 1panel-core 1panel-agent; do
        if command -v "$item" >/dev/null; then
            fail "检测到 $item，已停止全新安装。旧自用版请使用 --upgrade --check。"
        fi
    done
    for item in "$base_dir/1panel" /opt/1panel /etc/1panel /etc/systemd/system/1panel-{core,agent}.service \
        /usr/local/bin/{1panel,1pctl,1panel-core,1panel-agent} /usr/local/lib/1panel-custom; do
        [[ ! -e $item && ! -L $item ]] || fail "已有 $item，已停止全新安装。请先核对原有数据。"
    done
}

case $mode in
    install) check_empty ;;
    upgrade|check)
        [[ -d /run/systemd/system && -f /usr/local/bin/1pctl ]] ||
            fail "升级需要已安装的本机 systemd 版 1Panel。"
        command -v cmp >/dev/null || fail "请先安装 diffutils。"
        command -v python3 >/dev/null && python3 -I -c 'import sqlite3, ssl, sys; sys.exit(sys.version_info < (3,9))' ||
            fail "升级需要 Python 3.9+、SQLite 和 SSL 模块。"
        ;;
esac

releases=https://github.com/jklolixxs/1Panel/releases
download() {
    curl -q --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 20 \
        -fsSL -o "$2" "$1" || fail "下载 $2 失败，请检查 GitHub 连接。"
}
work=$(mktemp -d /tmp/1panel-xray.XXXXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
cat > release.pub <<'PUBLIC_KEY'
-----BEGIN PUBLIC KEY-----
MIIBojANBgkqhkiG9w0BAQEFAAOCAY8AMIIBigKCAYEAuE2OTOH+ELSBJFuhH4l2
dgio7tYlY+BjD1t7wEC6B0SUga139juTkLUxIl/sB5R8zDYtY1AraRrMt6AhuPJK
5LoZ0SEQaXA0VMw60Zm/K8IueQ9zgQUlWXgRCaq63Vr8K93LgxhG6JoJMiynvft6
/bSlUgltmNmX9trvzOlcJxoO2MORmGvePkFtnS5Hg0vcNEJi24/I6SQH037QIWmQ
WqKbBRXjjtr4gEgzilq35YMsNGVV9v2/2CBI/rSAZi0d9TcoTT65YSbVlhzQXlPf
ywCvtH5p4LDQlqZaiYMOvkvkJb3gBqTv70r2Tc1v+fK0UolcRjDCalyYgs1RsH+a
/c36yWqVRvJGg8yov7wc0BZ32C1hshZ7ighe3u3nbxRVa4TahcRyhSWXldha9MgK
V58apeKVHu90fRT1BwgLTJhgCAK6QHUNEH5JsUB39Z0or8OIehaLOTBf2hWz1Sem
qZDJwSkGnCUHdqllV3sVL59mvBx61vvMS/0PcflbF3UdAgMBAAE=
-----END PUBLIC KEY-----
PUBLIC_KEY

# The untrusted manifest may select only a strictly formatted version on this repository.
# Pin both the signature and the archive to that tag, even if Latest changes in between.
download "$releases/latest/download/SHA256SUMS" SHA256SUMS
archive=$(LC_ALL=C awk 'NF == 2 && $2 ~ /^1panel-v[0-9]+\.[0-9]+\.[0-9]+-xray\.[0-9]+-linux-amd64\.tar\.gz$/ {
    print $2; n++
} END { exit n != 1 }' SHA256SUMS) || fail "最新正式版清单中未找到唯一的 Xray 安装包。"
version=${archive#1panel-}
version=${version%-linux-amd64.tar.gz}
url=$releases/download/$version
download "$url/SHA256SUMS.sig" SHA256SUMS.sig
openssl dgst -sha256 -verify release.pub -signature SHA256SUMS.sig SHA256SUMS ||
    fail "发布清单签名无效，已停止。"
printf '1Panel Xray %s · Linux x86_64\n' "$version"
download "$url/$archive" "$archive"
awk -v f="$archive" '$2 == f && length($1) == 64 && $1 ~ /^[0-9a-f]+$/ {
    print $1 "  " f; n++
} END { exit n != 1 }' SHA256SUMS | sha256sum --check - || fail "安装包校验失败。"
tar --no-same-owner -xzf "$archive"
cd "${archive%.tar.gz}"
sha256sum --check --quiet FILES.sha256 || fail "包内文件校验失败。"
if [[ $version != v2.6.1-xray.1 ]]; then
    grep -Fxq "ORIGINAL_VERSION=$version" 1pctl || fail "安装包的版本号与发行标签不一致。"
fi

case $mode in
    verify) echo "签名、安装包和包内文件校验通过。未执行安装。" ;;
    install)
        check_empty
        # Keep the stock installer, but never replace an existing Docker configuration.
        bash install.sh "${install_args[@]}" --lang "$lang" --install-dir "$base_dir" \
            --configure-accelerator n --replace-daemon-json n
        ;;
    check|upgrade)
        if cmp -s 1panel-core /usr/local/bin/1panel-core && cmp -s 1panel-agent /usr/local/bin/1panel-agent && grep -Fxq "ORIGINAL_VERSION=$version" /usr/local/bin/1pctl; then
            echo "已是最新版本 $version，无需升级。"
            exit 0
        fi
        [[ -f migrate.py ]] || fail "本发行包不支持自动迁移。"
        python3 -I migrate.py --check
        if [[ $mode == upgrade ]]; then
            echo "即将备份并短暂重启 1Panel Core 和 Agent。"
            python3 -I migrate.py --apply
        fi
        ;;
esac
