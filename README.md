<p align="center">
  <img src="assets/duolink-logo.jpg" alt="Duolink" width="160" />
</p>

<h1 align="center">Duolink</h1>

<p align="center">
  Two-node <b>VLESS / XHTTP + TLS</b> relay — upload via Iran, download from kharej.<br/>
  English console · acme.sh certs · simple wizards · single Go binary
</p>

<p align="center">
  <a href="docs/GUIDE.fa.md">Persian guide</a>
  ·
  <code>v1.0.0</code>
</p>

---

## Protocol

Duolink works with **XHTTP over real TLS certificates** (Let's Encrypt / any PEM pair).

| Supported | Not supported |
|---|---|
| VLESS + **XHTTP** + **TLS** | Reality |
| Split upload (Iran) / download (kharej) | Single-path TCP Reality links |

Client profiles use `type=xhttp`, `security=tls`, and `downloadSettings` for the kharej leg.

---

## Install

On each Linux VPS (as root), same style as BackPack:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/mahdizo3181/Duolink/main/install.sh)
```

When it finishes it opens the menu. Later:

```bash
sudo duolink
```

The installer puts the binary at `/usr/local/bin/duolink`. If no GitHub release asset exists yet, it builds from source (needs `git` + `go`).

---

## TLS certificates (acme.sh)

Each public domain needs a TLS cert on **that** server (Iran domain on Iran, kharej domain on kharej).

**Firewall:** for standalone mode, open **TCP/80** temporarily so Let's Encrypt can reach the host.

### From the menu

```text
sudo duolink
→ 7 · TLS cert
→ 1 · Issue / renew
```

Enter the domain (DNS A/AAAA must already point here). Optional email. Mode: `standalone` (default) or `webroot`.

### From the CLI

```bash
# standalone (port 80 free)
sudo duolink cert issue up.example.com --email you@example.com

# or webroot
sudo duolink cert issue up.example.com --webroot /var/www/html

sudo duolink cert list
sudo duolink cert path up.example.com
```

Certs are installed to:

```text
/etc/duolink/certs/DOMAIN/fullchain.pem
/etc/duolink/certs/DOMAIN/privkey.pem
```

acme.sh is installed automatically on first issue (`~/.acme.sh`) and sets up renewals; renewals reload `duolink` when the unit exists.

---

## What it is

Not a classic VPN tunnel. Duolink is a **split-path relay**:

```text
Client ──upload──▶ Iran node ══mTLS link══▶ kharej node ──▶ Internet / panel
Client ◀─download──────────────────────── kharej node
```

| Piece | Role |
|---|---|
| `duolink serve` | Public TLS + HTTP/2 relay between the pair |
| Xray on kharej | Local VLESS/XHTTP core |
| Client profile | One link with `downloadSettings` |

---

## Quick start after install

**0. DNS + cert** on each VPS (see [TLS certificates](#tls-certificates-acmesh) above).

**1. Create the pair** (menu → Create pair, or):

```bash
duolink init \
  --upload up.example.org:443 \
  --download down.example.org:443 \
  --download-name down.example.org \
  --backhaul 203.0.113.10:9443 \
  --out duolink-pair
```

**2. Copy folders**

- `duolink-pair/exit` → kharej server  
- `duolink-pair/upload` → Iran server  

**3. Install the node role** (use the acme paths):

```bash
# kharej
sudo bash /usr/local/share/duolink/node-install.sh ./exit \
  /etc/duolink/certs/down.example.org/fullchain.pem \
  /etc/duolink/certs/down.example.org/privkey.pem

# Iran
sudo bash /usr/local/share/duolink/node-install.sh ./upload \
  /etc/duolink/certs/up.example.org/fullchain.pem \
  /etc/duolink/certs/up.example.org/privkey.pem
```

**4. Menu**

```bash
sudo duolink
```

```text
     ╭──╮━━━━╭──────╮
     │IR│    │kharej│
     ╰──╯    ╰──────╯
     DUOLINK  v1.0.0

   0 · Status
   1 · Create pair
   2 · Setup Iran
   3 · Setup kharej
   4 · Manage
   5 · Connect panel
   6 · Capacity
   7 · TLS cert
  10 · Exit
```

---

## Build from source

```bash
git clone https://github.com/mahdizo3181/Duolink.git
cd Duolink
go build -o bin/duolink ./cmd/duolink
```

Pack release archives:

```bash
bash scripts/pack-release.sh v1.0.0
# → dist/duolink_linux_amd64.tar.gz  dist/duolink_linux_arm64.tar.gz  dist/SHA256SUMS
```

---

## Commands

```text
init | menu | capacity | status | serve | cert
panel add /connect/NAME TARGET
user list | add | remove | link | json
front-config | fixture | bench | version | help
```

| Env | Meaning |
|---|---|
| `DUOLINK_DIR` | Node folder (default `/etc/duolink`) |
| `DUOLINK_TLS_DIR` / `CREDENTIALS_DIRECTORY` | `public.pem` + `public.key` for `serve` |
| `DUOLINK_BENCH_TOKEN` | Shared token for `fixture` / `bench` |

## Services

- `duolink.service` — relay (`duolink serve`)
- `duolink-core.service` — local Xray (kharej only)

## Tests

```bash
go test ./internal/serve/ -count=1
```
