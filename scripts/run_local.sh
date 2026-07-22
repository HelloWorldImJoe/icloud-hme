#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BIN="${BIN:-$ROOT/bin/icloud-hme}"
DATA_DIR="${DATA_DIR:-$ROOT/data}"
ADDR="${ADDR:-127.0.0.1:5321}"
exec "$BIN" -addr "$ADDR" -data "$DATA_DIR" "$@"
