#!/usr/bin/env bash
#
# Duolink installer — one command on the VPS (as root):
#
#   bash <(curl -fsSL https://raw.githubusercontent.com/mahdizo3181/Duolink/main/install.sh)
#
# Downloads a release binary when available; otherwise builds from source.
# When it finishes on an interactive terminal it opens the menu.
# Later, reopen any time with:  sudo duolink
#
set -euo pipefail

TEAL='\033[0;36m'; AMBER='\033[0;33m'; WHITE='\033[1;37m'; GRAY='\033[0;90m'; RED='\033[0;31m'; NC='\033[0m'
info() { echo -e "${WHITE}[*]${NC} $*"; }
ok()   { echo -e "${TEAL}[✓]${NC} $*"; }
warn() { echo -e "${GRAY}[!]${NC} $*"; }
err()  { echo -e "${RED}[x]${NC} $*" >&2; }

REPO="mahdizo3181/Duolink"
BIN_PATH="/usr/local/bin/duolink"
LIB_DIR="/usr/local/lib/duolink"
SHARE_DIR="/usr/local/share/duolink"

if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
  err "Please run as root (sudo)."
  err "  sudo bash <(curl -fsSL https://raw.githubusercontent.com/${REPO}/main/install.sh)"
  exit 1
fi

case "$(uname -s)" in
  Linux) ;;
  *) err "Duolink installer supports Linux only."; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64|amd64)  ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) err "Unsupported architecture: $(uname -m) (need amd64 or arm64)"; exit 1 ;;
esac

need() { command -v "$1" >/dev/null 2>&1 || { err "Missing dependency: $1"; exit 1; }; }
need curl
need tar
need install

tmpdir=$(mktemp -d)
trap 'rm -rf -- "$tmpdir"' EXIT

fetch() {
  curl -fsSL --connect-timeout 20 --retry 2 "$1" -o "$2"
}

install_files() {
  local bin="$1"
  local node_install="${2:-}"
  local acme_sh="${3:-}"
  [[ -x $bin ]] || { err "Binary not executable: $bin"; exit 1; }
  install -d -m 0755 "$LIB_DIR" "$SHARE_DIR"
  install -m 0755 "$bin" "$BIN_PATH"
  if [[ -n $node_install && -f $node_install ]]; then
    install -m 0755 "$node_install" "$SHARE_DIR/node-install.sh"
    ln -sfn "$SHARE_DIR/node-install.sh" "$LIB_DIR/node-install.sh"
  fi
  if [[ -n $acme_sh && -f $acme_sh ]]; then
    install -m 0755 "$acme_sh" "$SHARE_DIR/duolink-acme.sh"
    ln -sfn "$SHARE_DIR/duolink-acme.sh" "$LIB_DIR/duolink-acme.sh"
  fi
  ok "Installed $BIN_PATH"
  "$BIN_PATH" version >/dev/null
}

try_release() {
  info "Looking up latest release for linux-${ARCH}…"
  local api json tag asset url sums
  api="https://api.github.com/repos/${REPO}/releases/latest"
  if ! json=$(curl -fsSL --connect-timeout 15 "$api" 2>/dev/null); then
    warn "Could not reach GitHub releases API."
    return 1
  fi
  tag=$(printf '%s' "$json" | python3 -c 'import sys,json; print(json.load(sys.stdin).get("tag_name",""))' 2>/dev/null || true)
  [[ -n $tag ]] || { warn "No release published yet."; return 1; }

  asset="duolink_linux_${ARCH}.tar.gz"
  url="https://github.com/${REPO}/releases/download/${tag}/${asset}"
  info "Downloading ${asset} (${tag})"
  if ! fetch "$url" "$tmpdir/$asset"; then
    warn "Release asset missing: $asset"
    return 1
  fi

  # Optional checksum file next to the asset
  if fetch "https://github.com/${REPO}/releases/download/${tag}/SHA256SUMS" "$tmpdir/SHA256SUMS" 2>/dev/null; then
    if command -v sha256sum >/dev/null; then
      (cd "$tmpdir" && grep -E "[[:space:]]\\*?${asset}\$" SHA256SUMS | sha256sum -c -) || {
        err "Checksum mismatch — refusing to install."
        return 2
      }
      ok "Checksum verified"
    fi
  else
    warn "No SHA256SUMS with this release — installing unverified archive."
  fi

  tar -xzf "$tmpdir/$asset" -C "$tmpdir"
  local bin
  bin=$(find "$tmpdir" -type f -name duolink | head -1)
  [[ -n $bin ]] || { err "Archive has no duolink binary."; return 1; }
  chmod +x "$bin"
  local nis acme
  nis=$(find "$tmpdir" -type f -name node-install.sh | head -1 || true)
  acme=$(find "$tmpdir" -type f -name duolink-acme.sh | head -1 || true)
  install_files "$bin" "${nis:-}" "${acme:-}"
  return 0
}

try_source() {
  info "Building from source…"
  need git
  if ! command -v go >/dev/null 2>&1; then
    err "Go toolchain not found. Install Go, or publish a release asset."
    err "  https://go.dev/dl/"
    return 1
  fi
  local src="$tmpdir/src"
  git clone --depth 1 "https://github.com/${REPO}.git" "$src"
  (cd "$src" && GOPROXY="${GOPROXY:-https://proxy.golang.org,direct}" GOSUMDB="${GOSUMDB:-sum.golang.org}" go build -trimpath -ldflags='-s -w' -o "$tmpdir/duolink" ./cmd/duolink)
  chmod +x "$tmpdir/duolink"
  install_files "$tmpdir/duolink" "$src/node-install.sh" "$src/duolink-acme.sh"
}

info "Duolink installer · arch=${ARCH}"
if ! try_release; then
  try_source
fi

ok "Ready. Menu: sudo duolink"
echo -e "${AMBER}XHTTP + TLS${NC} only (not Reality). Issue certs: menu → 7 TLS cert, or: sudo duolink cert issue DOMAIN"
echo -e "${AMBER}node-install.sh${NC} → ${SHARE_DIR}/node-install.sh (for Iran / kharej pair install)"
echo -e "${AMBER}duolink-acme.sh${NC} → ${SHARE_DIR}/duolink-acme.sh"

if [[ -t 0 && -t 1 ]]; then
  info "Opening menu…"
  exec "$BIN_PATH"
else
  info "Non-interactive shell — skip menu. Run: sudo duolink"
fi
