#!/usr/bin/env bash
set -euo pipefail
fail() { echo "Duolink: $*" >&2; exit 1; }
[[ $(id -u) == 0 ]] || fail "Run with sudo."
[[ $# == 3 ]] || fail "Usage: sudo bash node-install.sh ROLE_FOLDER FULLCHAIN_PEM PRIVATE_KEY"
echo 'Duolink · two-node VLESS/XHTTP relay'
base=$(cd -- "$(dirname -- "$0")" && pwd)
node=$(realpath -- "$1")
cert=$(realpath -s -- "$2")
key=$(realpath -s -- "$3")
[[ -x $base/duolink ]] || fail "Place the duolink binary next to this script."
for input in "$node"/{node.json,link-ca.pem,link-cert.pem,link-key.pem} "$cert" "$key"; do
    [[ -s $input ]] || fail "Missing $input"
done
case "$cert$key" in *[!a-zA-Z0-9_./+-]*) fail "Use simple absolute certificate paths.";; esac
for tool in python3 systemctl install openssl getent useradd groupadd flock; do command -v "$tool" >/dev/null || fail "Missing $tool"; done
exec 9>/run/duolink-install.lock
flock -n 9 || fail "Another setup is running."
role=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["Role"])' "$node/node.json")
[[ $role == exit || $role == upload ]] || fail "Invalid node role."
for target in /etc/duolink /usr/local/bin/duolink /usr/local/lib/duolink /etc/systemd/system/duolink{,-core}.service; do
    [[ ! -e $target && ! -L $target ]] || fail "Already present: $target. This installer is for a fresh installation."
done
systemctl show-environment >/dev/null || fail "systemd must be running."
for unit in duolink.service duolink-core.service; do
    if systemctl cat "$unit" >/dev/null 2>&1; then fail "Unit already exists: $unit"; fi
done
openssl x509 -checkend 0 -in "$cert" -noout || fail "Certificate is expired."
"$base/duolink" version >/dev/null
stage=$(mktemp -d)
started=false
cleanup() {
    result=$?
    if ((result!=0)) && [[ $started == true ]]; then
        systemctl disable --now duolink.service >/dev/null 2>&1 || true
        if [[ $role == exit ]]; then systemctl disable --now duolink-core.service >/dev/null 2>&1 || true; fi
        rm -f /etc/systemd/system/duolink.service /etc/systemd/system/duolink-core.service /usr/local/bin/duolink
        rm -f /etc/duolink/{link-ca.pem,link-cert.pem,link-key.pem,node.json,core.json,public.pem,public.key}
        if [[ -f "$stage/xray" ]]; then rm -f /usr/local/lib/duolink/xray; rmdir /usr/local/lib/duolink 2>/dev/null || true; fi
        rmdir /etc/duolink || true
        systemctl daemon-reload
    fi
    rm -rf -- "$stage"
}
trap cleanup EXIT
if [[ $role == exit ]]; then
    if xray=$(command -v xray); then
        [[ $xray =~ ^/[a-zA-Z0-9_./+-]+$ ]] || fail "Unsupported Xray binary path."
        install -m 0755 "$xray" "$stage/xray"
    else
        case "$(uname -m)" in
            x86_64) asset=Xray-linux-64.zip; hash=b651f7e1d9966ee2c1b1ee1bf8b52c72771824d3065dce96bbc8bcc19ed95f82 ;;
            aarch64|arm64) asset=Xray-linux-arm64-v8a.zip; hash=64ed6858982a7f5eb85d88b811089063bd4f17561f4c8f44e0f1dc8e6f6430be ;;
            *) fail "Unsupported architecture." ;;
        esac
        echo "Fetching official Xray v26.11.9 for the exit server."
        curl --fail --location --retry 2 --max-time 180 -sS "https://github.com/XTLS/Xray-core/releases/download/v26.11.9/$asset" -o "$stage/core.zip"
        (cd "$stage" && printf '%s  core.zip\n' "$hash" | sha256sum -c -)
        python3 - "$stage" <<'PY'
import pathlib, shutil, sys, zipfile
d = pathlib.Path(sys.argv[1])
with zipfile.ZipFile(d / "core.zip") as src, src.open("xray") as exe, (d / "xray").open("xb") as out:
    shutil.copyfileobj(exe, out)
PY
        chmod 0755 "$stage/xray"
    fi
    "$stage/xray" run -test -c "$node/core.json" >/dev/null
    xray=/usr/local/lib/duolink/xray
fi
getent group duolink >/dev/null || groupadd --system duolink
id duolink >/dev/null 2>&1 || useradd --system --gid duolink --no-create-home --shell /usr/sbin/nologin duolink
cat > "$stage/common" <<'UNIT'
User=duolink
Group=duolink
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict
ProtectHome=yes
Restart=on-failure
RestartSec=3
TimeoutStopSec=15
UNIT
fd_limit=$(cat /proc/sys/fs/nr_open)
[[ $fd_limit =~ ^[0-9]+$ ]] || fail "Cannot read system file limit."
echo "LimitNOFILE=$fd_limit" >> "$stage/common"
{
    echo '[Unit]'
    echo 'Description=Duolink streaming relay'
    echo 'After=network-online.target'
    echo 'Wants=network-online.target'
    if [[ $role == exit ]]; then echo 'Wants=duolink-core.service'; echo 'After=duolink-core.service'; fi
    echo '[Service]'
    cat "$stage/common"
    echo 'AmbientCapabilities=CAP_NET_BIND_SERVICE'
    echo 'CapabilityBoundingSet=CAP_NET_BIND_SERVICE'
    systemd_version=$(systemctl --version | awk 'NR==1{print $2}')
    if ((systemd_version >= 247)); then
        echo "LoadCredential=public.pem:$cert"
        echo "LoadCredential=public.key:$key"
        echo 'Environment=DUOLINK_TLS_DIR=%d'
    else
        echo "ExecStartPre=+/usr/bin/install -o root -g duolink -m 0640 $cert /etc/duolink/public.pem"
        echo "ExecStartPre=+/usr/bin/install -o root -g duolink -m 0640 $key /etc/duolink/public.key"
    fi
    echo 'ExecStart=/usr/local/bin/duolink serve'
    echo '[Install]'
    echo 'WantedBy=multi-user.target'
} > "$stage/duolink.service"
if [[ $role == exit ]]; then
    {
        echo '[Unit]'
        echo 'Description=Duolink local XHTTP core'
        echo 'After=network-online.target'
        echo '[Service]'
        cat "$stage/common"
        echo 'CapabilityBoundingSet='
        echo "ExecStart=$xray run -c /etc/duolink/core.json"
        echo '[Install]'
        echo 'WantedBy=multi-user.target'
    } > "$stage/duolink-core.service"
fi
started=true
if [[ -f "$stage/xray" ]]; then install -d -m 0755 /usr/local/lib/duolink; install -m 0755 "$stage/xray" "$xray"; fi
install -d -o root -g duolink -m 2750 /etc/duolink
for file in node.json link-cert.pem link-key.pem link-ca.pem; do install -o root -g duolink -m 0640 "$node/$file" "/etc/duolink/$file"; done
if [[ $role == exit ]]; then install -o root -g duolink -m 0640 "$node/core.json" /etc/duolink/core.json; fi
install -m 0755 "$base/duolink" /usr/local/bin/duolink
install -m 0644 "$stage"/*.service /etc/systemd/system/
systemctl daemon-reload
if [[ $role == exit ]]; then systemctl enable --now duolink-core; fi
systemctl enable --now duolink
core_ready() {
    [[ $role == upload ]] && return 0
    systemctl is-active --quiet duolink-core || return 1
    python3 - "$node/core.json" <<'PY'
import json, socket, sys
with open(sys.argv[1]) as f:
    inbound = json.load(f)["inbounds"][0]
try:
    with socket.create_connection((inbound["listen"], inbound["port"]), timeout=1):
        pass
except OSError:
    sys.exit(1)
PY
}
for attempt in {1..10}; do
    if /usr/local/bin/duolink status >/dev/null 2>&1 && core_ready; then echo "Duolink is running. Menu: sudo duolink"; exit 0; fi
    sleep 1
done
journalctl -u duolink -u duolink-core -n 12 --no-pager >&2 || true
fail "Local readiness check failed."
