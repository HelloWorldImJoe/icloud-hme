#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ADDR_FILE="$ROOT/runtime/icloud-hme.addr"
ADDR="${ADDR:-$(cat "$ADDR_FILE" 2>/dev/null || echo 127.0.0.1:5321)}"
python3 "$ROOT/scripts/sync_chatgpt_auto_register.py" "$@"
code=$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -X POST "http://$ADDR/api/reload" || true)
if [[ "$code" == "200" ]]; then
  echo "reload: ok ($ADDR)"
else
  echo "reload: skipped/failed http=$code ($ADDR)"
fi
