#!/usr/bin/env bash
#
# Duolink TLS helper (acme.sh) — issue / renew Let's Encrypt certs for XHTTP+TLS.
#
#   sudo bash duolink-acme.sh issue DOMAIN [--email you@example.com] [--webroot /var/www/html]
#   sudo bash duolink-acme.sh path DOMAIN
#   sudo bash duolink-acme.sh list
#
# Certs land in:  /etc/duolink/certs/DOMAIN/{fullchain.pem,privkey.pem}
# Use those paths with node-install.sh.
#
set -euo pipefail

TEAL='\033[0;36m'; WHITE='\033[1;37m'; GRAY='\033[0;90m'; RED='\033[0;31m'; NC='\033[0m'
info() { echo -e "${WHITE}[*]${NC} $*"; }
ok()   { echo -e "${TEAL}[✓]${NC} $*"; }
warn() { echo -e "${GRAY}[!]${NC} $*"; }
err()  { echo -e "${RED}[x]${NC} $*" >&2; }

CERT_ROOT="/etc/duolink/certs"
ACME_HOME="${ACME_HOME:-/root/.acme.sh}"
ACME_BIN="$ACME_HOME/acme.sh"

need() { command -v "$1" >/dev/null 2>&1 || { err "Missing dependency: $1"; exit 1; }; }

need_root() {
  if [[ ${EUID:-$(id -u)} -ne 0 ]]; then
    err "Run as root (sudo)."
    exit 1
  fi
}

ensure_acme() {
  local email="${1:-}"
  if [[ -x $ACME_BIN ]]; then
    return 0
  fi
  need curl
  info "Installing acme.sh…"
  if [[ -n $email ]]; then
    curl -fsSL https://get.acme.sh | sh -s email="$email"
  else
    curl -fsSL https://get.acme.sh | sh
  fi
  # Fresh install may need a re-login; invoke via explicit path.
  if [[ ! -x $ACME_BIN ]]; then
    err "acme.sh install failed (expected $ACME_BIN)."
    exit 1
  fi
  ok "acme.sh ready"
}

reload_cmd() {
  if command -v systemctl >/dev/null 2>&1 && systemctl cat duolink.service >/dev/null 2>&1; then
    echo "systemctl try-reload-or-restart duolink.service"
  else
    echo "true"
  fi
}

cmd_path() {
  local domain="${1:-}"
  [[ -n $domain ]] || { err "Usage: path DOMAIN"; exit 1; }
  echo "$CERT_ROOT/$domain/fullchain.pem"
  echo "$CERT_ROOT/$domain/privkey.pem"
}

cmd_list() {
  if [[ ! -d $CERT_ROOT ]]; then
    warn "No certs yet under $CERT_ROOT"
    return 0
  fi
  local d name
  for d in "$CERT_ROOT"/*; do
    [[ -d $d ]] || continue
    name=$(basename "$d")
    if [[ -s $d/fullchain.pem && -s $d/privkey.pem ]]; then
      ok "$name  →  $d/"
    else
      warn "$name  (incomplete)"
    fi
  done
}

cmd_issue() {
  need_root
  need curl
  need openssl

  local domain="" email="" webroot="" server="letsencrypt"
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --email) email="${2:-}"; shift 2 ;;
      --webroot) webroot="${2:-}"; shift 2 ;;
      --server) server="${2:-}"; shift 2 ;;
      -*) err "Unknown flag: $1"; exit 1 ;;
      *)
        if [[ -z $domain ]]; then domain=$1; shift
        else err "Unexpected arg: $1"; exit 1
        fi
        ;;
    esac
  done
  [[ -n $domain ]] || { err "Usage: issue DOMAIN [--email E] [--webroot DIR]"; exit 1; }

  if [[ ! $domain =~ ^[A-Za-z0-9._-]+$ ]]; then
    err "Domain looks invalid: $domain"
    exit 1
  fi

  ensure_acme "$email"

  local out="$CERT_ROOT/$domain"
  install -d -m 0755 "$CERT_ROOT"
  install -d -m 0750 "$out"

  info "Issuing certificate for ${domain}…"
  warn "DNS A/AAAA for ${domain} must point to this server."

  local issue_rc=0
  set +e
  if [[ -n $webroot ]]; then
    [[ -d $webroot ]] || { err "Webroot not found: $webroot"; exit 1; }
    info "Mode: webroot ($webroot)"
    "$ACME_BIN" --issue -d "$domain" -w "$webroot" --server "$server"
    issue_rc=$?
  else
    info "Mode: standalone (port 80 must be free + open in firewall)"
    if command -v ss >/dev/null 2>&1 && ss -lnt 2>/dev/null | grep -qE '[:.]80\s'; then
      warn "Something is listening on :80 — standalone may fail. Stop it or use --webroot."
    fi
    "$ACME_BIN" --issue -d "$domain" --standalone --server "$server"
    issue_rc=$?
  fi
  set -e

  # 0 = new cert, 2 = still valid / unchanged
  if [[ $issue_rc -ne 0 && $issue_rc -ne 2 ]]; then
    err "Issue failed (exit $issue_rc). Check DNS and inbound TCP/80."
    exit 1
  fi

  local reload
  reload=$(reload_cmd)
  info "Installing into $out"
  "$ACME_BIN" --install-cert -d "$domain" \
    --ecc \
    --fullchain-file "$out/fullchain.pem" \
    --key-file "$out/privkey.pem" \
    --reloadcmd "$reload" 2>/dev/null \
  || "$ACME_BIN" --install-cert -d "$domain" \
    --fullchain-file "$out/fullchain.pem" \
    --key-file "$out/privkey.pem" \
    --reloadcmd "$reload"

  [[ -s $out/fullchain.pem && -s $out/privkey.pem ]] || {
    err "Cert files missing after install-cert."
    exit 1
  }
  chmod 0640 "$out/fullchain.pem" "$out/privkey.pem"

  ok "Certificate ready:"
  echo "  fullchain: $out/fullchain.pem"
  echo "  privkey:   $out/privkey.pem"
  echo
  info "Use with node-install:"
  echo "  sudo bash /usr/local/share/duolink/node-install.sh ./ROLE \\"
  echo "    $out/fullchain.pem $out/privkey.pem"
}

usage() {
  cat <<'EOF'
Duolink acme.sh helper (XHTTP + TLS certificates)

  sudo bash duolink-acme.sh issue DOMAIN [--email you@example.com] [--webroot /var/www/html]
  sudo bash duolink-acme.sh path DOMAIN
  sudo bash duolink-acme.sh list

Standalone mode needs port 80 open temporarily.
Prefer a real email for Let's Encrypt expiry notices.
EOF
}

main() {
  local cmd="${1:-}"
  shift || true
  case "$cmd" in
    issue) cmd_issue "$@" ;;
    path)  cmd_path "$@" ;;
    list)  cmd_list "$@" ;;
    -h|--help|help|"") usage ;;
    *) err "Unknown command: $cmd"; usage; exit 1 ;;
  esac
}

main "$@"
