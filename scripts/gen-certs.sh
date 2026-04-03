#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT="$ROOT/certs"
mkdir -p "$OUT"

mk_pair() {
  local name="$1"
  openssl req -x509 -newkey rsa:2048 -nodes \
    -keyout "$OUT/${name}.key" \
    -out "$OUT/${name}.pem" \
    -days 825 -subj "/CN=localhost/O=SSL-Pinning-Lab/C=BY" \
    -addext "subjectAltName=DNS:localhost,IP:127.0.0.1,IP:::1"
}

mk_pair server-a
mk_pair server-b

echo "Generated:"
echo "  $OUT/server-a.{key,pem}  — валидный для клиента (зашит server-a.pem)"
echo "  $OUT/server-b.{key,pem}  — другой сертификат (pinning должен падать)"
