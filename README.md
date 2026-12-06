<p align="center">
  <img src="assets/duolink-logo.jpg" alt="Duolink" width="160" />
</p>

<h1 align="center">Duolink</h1>

<p align="center">
  Two-node <b>VLESS / XHTTP</b> relay — upload via Iran, download from kharej.<br/>
  English console · simple wizards · single Go binary
</p>

<p align="center">
  <a href="docs/GUIDE.fa.md">Persian guide</a>
  ·
  <code>v1.0.0</code>
</p>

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

**1. Create the pair** (menu → Create pair, or):

```bash
duolink init \
  --upload up.example.org:443 \
  --download down.example.org:443 \
  --download-name tls.example.org \
  --backhaul link.example.org:9443 \
  --out duolink-pair
```

**2. Copy folders**

- `duolink-pair/exit` → kharej server  
- `duolink-pair/upload` → Iran server  

**3. Install the node role** (binary already on PATH; script is also at `/usr/local/share/duolink/node-install.sh`):

```bash
sudo bash /usr/local/share/duolink/node-install.sh ./exit   /path/fullchain.pem /path/privkey.pem
sudo bash /usr/local/share/duolink/node-install.sh ./upload /path/fullchain.pem /path/privkey.pem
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
init | menu | capacity | status | serve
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
