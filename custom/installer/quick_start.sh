#!/usr/bin/env bash
# This installer trusts the key in the copy you have reviewed, not a key from the release.
set -euo pipefail
umask 077
[[ $(id -u) == 0 ]] || { echo 'Run this installer as root.' >&2; exit 1; }
[[ $(uname -s) == Linux && $(uname -m) == x86_64 ]] || { echo 'Linux x86_64 required.' >&2; exit 1; }
for tool in curl tar sha256sum openssl; do command -v "$tool" >/dev/null; done
version=${PANEL_CUSTOM_VERSION:-v2.6.1-custom.1}
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+-custom\.[0-9]+$ ]] || exit 2
package=1panel-$version-linux-amd64
base=https://github.com/jklolixxs/1Panel/releases/download/$version
dir=$(mktemp -d)
trap 'rm -rf -- "$dir"' EXIT
cd "$dir"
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
for file in SHA256SUMS SHA256SUMS.sig "$package.tar.gz"; do
    curl --proto '=https' --proto-redir '=https' --retry 3 -fsSL -o "$file" "$base/$file"
done
openssl dgst -sha256 -verify release.pub -signature SHA256SUMS.sig SHA256SUMS
awk -v f="$package.tar.gz" '$2==f && length($1)==64 {print $1"  "f; n++} END {exit n!=1}' SHA256SUMS | sha256sum -c -
tar -xzf "$package.tar.gz" --no-same-owner
cd "$package"
sha256sum -c --quiet FILES.sha256
if [[ ${1:-} == --upgrade ]]; then
    shift
    bash upgrade.sh "$@"
else
    bash install.sh "$@"
fi
