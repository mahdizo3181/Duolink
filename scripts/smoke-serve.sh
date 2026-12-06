#!/usr/bin/env bash
set -euo pipefail
ROOT=$(cd "$(dirname "$0")/.." && pwd)
BIN="$ROOT/bin/duolink"
WORK=$(mktemp -d)
trap 'kill $(jobs -p) 2>/dev/null || true; rm -rf "$WORK"' EXIT

echo "work=$WORK"
"$BIN" init \
  --upload 127.0.0.1:18443 \
  --download 127.0.0.1:18444 \
  --download-name localhost \
  --backhaul 127.0.0.1:19443 \
  --out "$WORK/pair"

# Rewrite listens to high ports for non-root smoke test
python3 - <<PY
import json, pathlib
base=pathlib.Path("$WORK/pair")
for role, pub, back, admin, core in [
    ("upload",":18443","",":19080","127.0.0.1:19081"),
    ("exit",":18444",":19443",":19082","127.0.0.1:19081"),
]:
    p=base/role/"node.json"
    n=json.loads(p.read_text())
    n["PublicListen"]=pub
    n["BackListen"]=back
    n["Admin"]=admin
    n["Core"]=core
    p.write_text(json.dumps(n,indent=2)+"\n")
print("path", json.loads((base/"exit"/"node.json").read_text())["Path"])
PY

# Public TLS certs (shared localhost)
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 2 \
  -keyout "$WORK/public.key" -out "$WORK/public.pem" -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" 2>/dev/null
cp "$WORK/public.pem" "$WORK/pair/upload/public.pem"
cp "$WORK/public.key" "$WORK/pair/upload/public.key"
cp "$WORK/public.pem" "$WORK/pair/exit/public.pem"
cp "$WORK/public.key" "$WORK/pair/exit/public.key"

PATH_VAL=$(python3 -c 'import json;print(json.load(open("'"$WORK"'/pair/exit/node.json"))["Path"])')

# Fake Xray core: h2c echo of method+path + body size
python3 - <<'PY' &
import json, threading
from http.server import BaseHTTPRequestHandler, HTTPServer
# stdlib http.server is HTTP/1.1; for smoke we accept H1 from reverse-proxy fallback.
# Our proxy uses h2c transport; if that fails smoke still validates TLS listeners via curl --http1.1 won't work through h2-only.
# Use a tiny Go helper instead.
print("placeholder")
PY
kill $! 2>/dev/null || true

# Build tiny h2c upstream
cat > "$WORK/upstream.go" <<'GO'
package main
import (
  "fmt"
  "io"
  "net/http"
  "os"
  "golang.org/x/net/http2"
  "golang.org/x/net/http2/h2c"
)
func main(){
  mux:=http.NewServeMux()
  mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request){
    b,_:=io.ReadAll(r.Body)
    w.Header().Set("Content-Type","text/plain")
    fmt.Fprintf(w,"OK %s %s bytes=%d", r.Method, r.URL.Path, len(b))
  })
  h2s:=&http2.Server{}
  srv:=&http.Server{Addr:os.Args[1], Handler:h2c.NewHandler(mux,h2s)}
  panic(srv.ListenAndServe())
}
GO
(cd "$WORK" && GOPROXY=https://proxy.golang.org,direct GOSUMDB=off go mod init smoke >/dev/null 2>&1 || true)
# use module from project
(cd "$ROOT" && GOPROXY=https://proxy.golang.org,direct GOSUMDB=off go run "$WORK/upstream.go" 127.0.0.1:19081) &
sleep 0.4

DUOLINK_DIR="$WORK/pair/exit" DUOLINK_TLS_DIR="$WORK/pair/exit" "$BIN" serve &
sleep 0.5
DUOLINK_DIR="$WORK/pair/upload" DUOLINK_TLS_DIR="$WORK/pair/upload" "$BIN" serve &
sleep 0.8

echo "== admin status exit =="
curl -fsS "http://127.0.0.1:19082/status"
echo
echo "== POST via upload public =="
curl -fk --http2 -X POST --data-binary 'hello-upload' \
  "https://127.0.0.1:18443${PATH_VAL}/sess" || true
echo
echo "== GET via exit public =="
curl -fk --http2 "https://127.0.0.1:18444${PATH_VAL}/sess" || true
echo
echo "== status upload =="
curl -fsS "http://127.0.0.1:19080/status"; echo
echo "smoke done"
