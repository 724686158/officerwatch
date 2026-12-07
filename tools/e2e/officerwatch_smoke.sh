#!/bin/bash
# 端到端冒烟：真登录 officerwatch → 抓看板 → 查 /api/status。
#
# 用法：BASE=https://你的域名/officerwatch PASSWORD=看板密码 bash tools/e2e/officerwatch_smoke.sh
#
# 刚重启的进程可能需要几十秒才完成第一次抓取，所以这里会轮询等待（默认 120 秒），
# 而不是一次判死。退出码 0 = 采集器在线且最近 15 分钟有抓取。
set -euo pipefail

BASE="${BASE:-http://127.0.0.1:8795/officerwatch}"
PASSWORD="${PASSWORD:?需要 PASSWORD（config.json 里的 auth.password）}"
WAIT_SECONDS="${WAIT_SECONDS:-120}"
JAR=$(mktemp)
trap 'rm -f "$JAR"' EXIT

code=$(curl -s -c "$JAR" -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/login")
echo "  GET  /login  → $code"
code=$(curl -s -b "$JAR" -c "$JAR" -o /dev/null -w '%{http_code}' --max-time 20 \
  -d "password=$PASSWORD" "$BASE/login")
echo "  POST /login  → $code"
code=$(curl -s -b "$JAR" -o /dev/null -w '%{http_code}' --max-time 20 "$BASE/")
echo "  GET  /       → $code"

deadline=$(( $(date +%s) + WAIT_SECONDS ))
while :; do
  status=$(curl -s -b "$JAR" --max-time 20 "$BASE/api/status" || true)
  if python3 - "$status" "$WAIT_SECONDS" <<'PY'; then
import json, sys, datetime, time

raw, wait = sys.argv[1], int(sys.argv[2])
try:
    d = json.loads(raw)
except Exception:
    print("  /api/status 不是 JSON，重试…")
    sys.exit(1)
stats = d.get("stats", {})
last = stats.get("lastFetch") or ""
age = None
if last:
    t = datetime.datetime.fromisoformat(last.replace("Z", "+00:00"))
    age = (datetime.datetime.now(datetime.timezone.utc) - t).total_seconds()
if age is None:
    # 刚重启还没抓成功过：这是**暂态**，等它，不要判死。
    print(f"  等待首次抓取…（已抓 {stats.get('fetched')}，失败 {stats.get('errors')}）")
    sys.exit(1)
print(f"  版本 {d.get('version')}｜已抓 {stats.get('fetched')} 条｜匹配 {stats.get('matched')}｜失败 {stats.get('errors')}")
print(f"  最后抓取 {last}（{age/60:.0f} 分钟前）")
if age > 900:
    print("  FAIL：超过 15 分钟没有抓取")
    sys.exit(2)
if stats.get("lastError"):
    print(f"  最近错误：{stats['lastError'][:100]}")
print("  PASS")
sys.exit(0)
PY
    break
  fi
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "  FAIL：${WAIT_SECONDS}s 内没有完成一次抓取"
    exit 1
  fi
  sleep 5
done
