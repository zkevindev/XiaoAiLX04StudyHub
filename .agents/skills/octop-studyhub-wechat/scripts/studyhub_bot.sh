#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SKILL_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
if [[ -f "${SKILL_ROOT}/config.env" ]]; then
    # shellcheck disable=SC1091
    source "${SKILL_ROOT}/config.env"
fi
STUDYHUB_URL="${STUDYHUB_URL:-http://127.0.0.1:8765}"
STUDYHUB_URL="${STUDYHUB_URL%/}"
STUDYHUB_BOT_TOKEN="${STUDYHUB_BOT_TOKEN:-}"
[[ -n "$STUDYHUB_BOT_TOKEN" ]] || { echo "ERROR: STUDYHUB_BOT_TOKEN is not set" >&2; exit 1; }

ACTION="${1:-}"
shift || true

post_json() {
    curl -fsS -X POST "${STUDYHUB_URL}${1}" \
        -H "Authorization: Bearer ${STUDYHUB_BOT_TOKEN}" \
        -H "Content-Type: application/json; charset=utf-8" \
        --data-binary "$2"
}

get_api() {
    curl -fsS "${STUDYHUB_URL}${1}" -H "Authorization: Bearer ${STUDYHUB_BOT_TOKEN}"
}

case "$ACTION" in
    summary)
        Q="$(python3 -c 'import urllib.parse,sys; q={}; (sys.argv[1] and q.__setitem__("date",sys.argv[1])); (sys.argv[2] and q.__setitem__("child",sys.argv[2])); print(("?"+urllib.parse.urlencode(q)) if q else "")' "${1:-}" "${2:-}")"
        get_api "/api/v1/bot/summary${Q}" ;;
    todos)
        Q="$(python3 -c 'import urllib.parse,sys; q={}; (sys.argv[1] and q.__setitem__("date",sys.argv[1])); (sys.argv[2] and q.__setitem__("child",sys.argv[2])); print(("?"+urllib.parse.urlencode(q)) if q else "")' "${1:-}" "${2:-}")"
        get_api "/api/v1/bot/todos${Q}" ;;
    assign)
        PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"raw_text": sys.argv[1], "task_date": sys.argv[2], "child_name": sys.argv[3], "announce_tts": True}, ensure_ascii=False))' "${1:-}" "${2:-}" "${3:-}")"
        post_json "/api/v1/bot/todos" "$PAYLOAD" ;;
    message)
        PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"content": sys.argv[1], "sender": sys.argv[2], "device_name": sys.argv[3]}, ensure_ascii=False))' "${1:-}" "${2:-爸爸妈妈}" "${3:-}")"
        post_json "/api/v1/bot/message" "$PAYLOAD" ;;
    stars)
        PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"delta": int(sys.argv[1]), "reason": sys.argv[2], "child_name": sys.argv[3]}, ensure_ascii=False))' "${1:-1}" "${2:-家长微信奖励}" "${3:-}")"
        post_json "/api/v1/bot/stars" "$PAYLOAD" ;;
    story)
        PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"topic": sys.argv[1], "category": sys.argv[2], "device_name": sys.argv[3]}, ensure_ascii=False))' "${1:-}" "${2:-bedtime}" "${3:-}")"
        post_json "/api/v1/bot/story" "$PAYLOAD" ;;
    devices)
        get_api "/api/v1/bot/devices" ;;
    profiles)
        get_api "/api/v1/bot/profiles" ;;
    control)
        PAYLOAD="$(python3 -c 'import json,sys; a=sys.argv[1]; v=sys.argv[2]; d={"action":a,"device_name":sys.argv[3]}; (a=="volume" and v and d.__setitem__("volume",int(v))); (a=="night_mode" and d.__setitem__("enabled", v not in ("0","false","off","关闭"))); print(json.dumps(d, ensure_ascii=False))' "${1:-}" "${2:-}" "${3:-}")"
        post_json "/api/v1/bot/device-control" "$PAYLOAD" ;;
    command)
        PAYLOAD="$(python3 -c 'import json,sys; print(json.dumps({"text": sys.argv[1]}, ensure_ascii=False))' "${1:-}")"
        post_json "/api/v1/bot/command" "$PAYLOAD" ;;
    *)
        echo "Usage: studyhub_bot.sh <summary|todos|assign|message|stars|story|devices|profiles|control|command> [args...]" >&2
        exit 1 ;;
esac
