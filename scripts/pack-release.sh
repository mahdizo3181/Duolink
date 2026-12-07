#!/usr/bin/env bash
# Build release archives: duolink_linux_amd64.tar.gz / arm64 + SHA256SUMS
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
ver=${1:-$(git -C "$root" describe --tags --always 2>/dev/null || echo dev)}
out="$root/dist"
rm -rf "$out" && mkdir -p "$out"
export CGO_ENABLED=0
for arch in amd64 arm64; do
  dir="$out/duolink_linux_${arch}"
  mkdir -p "$dir"
  GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w -X github.com/duolink/duolink/internal/menu.Version=${ver#v}" \
    -o "$dir/duolink" "$root/cmd/duolink"
  cp "$root/node-install.sh" "$dir/"
  cp "$root/duolink-acme.sh" "$dir/"
  cp "$root/README.md" "$dir/" 2>/dev/null || true
  tar -C "$out" -czf "$out/duolink_linux_${arch}.tar.gz" "duolink_linux_${arch}"
  rm -rf "$dir"
  echo "wrote $out/duolink_linux_${arch}.tar.gz"
done
(cd "$out" && sha256sum duolink_linux_*.tar.gz > SHA256SUMS)
echo "wrote $out/SHA256SUMS"
cat "$out/SHA256SUMS"
