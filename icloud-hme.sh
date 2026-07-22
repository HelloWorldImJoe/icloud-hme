#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN="${BIN:-$ROOT/bin/icloud-hme}"
DEFAULT_HOST="127.0.0.1"
DEFAULT_PORT="5321"
ADDR_FILE="${ADDR_FILE:-$ROOT/runtime/icloud-hme.addr}"
DATA_DIR="${DATA_DIR:-$ROOT/data}"
RUNTIME_DIR="${RUNTIME_DIR:-$ROOT/runtime}"
PID_FILE="${PID_FILE:-$RUNTIME_DIR/icloud-hme.pid}"
LOG_FILE="${LOG_FILE:-$RUNTIME_DIR/icloud-hme.log}"

mkdir -p "$RUNTIME_DIR" "$DATA_DIR"

saved_addr() {
  if [[ -f "$ADDR_FILE" ]]; then
    cat "$ADDR_FILE"
  else
    echo "${ADDR:-${DEFAULT_HOST}:${DEFAULT_PORT}}"
  fi
}

split_host_port() {
  local addr="$1"
  if [[ "$addr" == *:* ]]; then
    echo "${addr%:*} ${addr##*:}"
  else
    echo "$DEFAULT_HOST $addr"
  fi
}

port_free() {
  local host="$1" port="$2"
  python3 - "$host" "$port" <<'PYCHECK'
import socket, sys
host = sys.argv[1]
port = int(sys.argv[2])
s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
try:
    s.bind((host, port))
except OSError:
    sys.exit(1)
finally:
    s.close()
PYCHECK
}

choose_addr() {
  if [[ -n "${ADDR:-}" ]]; then
    read -r host port <<<"$(split_host_port "$ADDR")"
    if port_free "$host" "$port"; then
      echo "$host:$port"
      return 0
    fi
    echo "指定端口已被占用: $host:$port" >&2
    return 1
  fi
  local host="$DEFAULT_HOST"
  for port in $(seq "$DEFAULT_PORT" 5340); do
    if port_free "$host" "$port"; then
      echo "$host:$port"
      return 0
    fi
  done
  echo "未找到空闲端口: ${host}:${DEFAULT_PORT}-5340" >&2
  return 1
}

build_if_missing() {
  if [[ -x "$BIN" ]]; then
    return 0
  fi
  if ! command -v go >/dev/null 2>&1; then
    echo "找不到可执行文件: $BIN"
    echo "请先安装 Go 后执行: go build -o bin/icloud-hme ."
    exit 1
  fi
  mkdir -p "$(dirname "$BIN")"
  (cd "$ROOT" && go build -o "$BIN" .)
}

is_running() {
  [[ -f "$PID_FILE" ]] || return 1
  local pid
  pid="$(cat "$PID_FILE" 2>/dev/null || true)"
  [[ -n "$pid" ]] || return 1
  kill -0 "$pid" 2>/dev/null
}

wait_health() {
  local addr="$1"
  for _ in {1..30}; do
    local code
    code="$(curl -sS --max-time 2 -o /dev/null -w '%{http_code}' "http://$addr/api/status" 2>/dev/null || true)"
    if [[ "$code" == "200" ]]; then
      return 0
    fi
    sleep 0.2
  done
  return 1
}

start() {
  build_if_missing
  if is_running; then
    echo "已在运行: pid=$(cat "$PID_FILE"), addr=$(saved_addr)"
    return 0
  fi
  local addr
  addr="$(choose_addr)"
  echo "$addr" > "$ADDR_FILE"
  ICLOUD_HME_ADDR="$addr" ICLOUD_HME_DATA_DIR="$DATA_DIR" ICLOUD_HME_LOG_FILE="$LOG_FILE" \
    nohup "$BIN" -addr "$addr" -data "$DATA_DIR" >> "$LOG_FILE" 2>&1 &
  echo $! > "$PID_FILE"
  if wait_health "$addr" && is_running; then
    echo "已启动: pid=$(cat "$PID_FILE"), addr=$addr"
    echo "Web 管理界面: http://$addr/"
    echo "日志: $LOG_FILE"
  else
    echo "启动可能失败，查看日志: $LOG_FILE"
    tail -80 "$LOG_FILE" 2>/dev/null || true
    exit 1
  fi
}

stop() {
  if ! is_running; then
    echo "未运行"
    rm -f "$PID_FILE"
    return 0
  fi
  local pid
  pid="$(cat "$PID_FILE")"
  kill "$pid" 2>/dev/null || true
  for _ in {1..30}; do
    if ! kill -0 "$pid" 2>/dev/null; then
      rm -f "$PID_FILE"
      echo "已停止: pid=$pid"
      return 0
    fi
    sleep 0.2
  done
  echo "进程仍在退出中: pid=$pid"
}

status() {
  local addr
  addr="$(saved_addr)"
  if is_running; then
    echo "运行中: pid=$(cat "$PID_FILE"), addr=$addr"
    local code
    code="$(curl -sS --max-time 3 -o /dev/null -w '%{http_code}' "http://$addr/api/status" 2>/dev/null || true)"
    echo "健康检查: HTTP ${code:-none}"
    echo "Web 管理界面: http://$addr/"
    echo "日志: $LOG_FILE"
  else
    echo "未运行"
    echo "默认启动端口: ${DEFAULT_HOST}:${DEFAULT_PORT}（占用时自动选择 5322-5340）"
  fi
}

reload_config() {
  local addr code
  addr="$(saved_addr)"
  code="$(curl -sS --max-time 10 -o /dev/null -w '%{http_code}' -X POST "http://$addr/api/reload" || true)"
  echo "reload: HTTP $code ($addr)"
}

case "${1:-status}" in
  start) start ;;
  stop) stop ;;
  restart) stop; start ;;
  status) status ;;
  reload) reload_config ;;
  logs) touch "$LOG_FILE"; tail -f "$LOG_FILE" ;;
  sync-cookies) ADDR="$(saved_addr)" "$ROOT/scripts/refresh_cookies_and_reload.sh" ;;
  *)
    cat <<EOF
用法: $0 {start|stop|restart|status|reload|logs|sync-cookies}

默认端口: ${DEFAULT_HOST}:${DEFAULT_PORT}
端口策略: 5321 被占用时自动选择 5322-5340 的空闲端口，并写入 runtime/icloud-hme.addr
环境变量:
  ADDR=127.0.0.1:5321   # 手动指定地址；如被占用则启动失败
  DATA_DIR=$DATA_DIR
  BIN=$BIN
EOF
    exit 2
    ;;
esac
