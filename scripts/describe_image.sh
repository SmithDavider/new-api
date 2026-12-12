#!/usr/bin/env bash
# 识别本地图片或公开图片 URL，走本机 CC Switch。
set -euo pipefail

if [ $# -lt 1 ]; then
  echo "用法: $0 <图片路径或URL> [提示词]" >&2
  exit 1
fi

src="$1"
prompt="${2:-请识别并描述这张图片}"
api="${CCSWITCH_API:-http://127.0.0.1:15721/v1/chat/completions}"
model="${CCSWITCH_MODEL:-sensenova-6.8-flash-lite}"

if [[ "$src" == http://* || "$src" == https://* ]]; then
  image_url="$src"
else
  mime="$(file -b --mime-type "$src")"
  b64="$(base64 < "$src")"
  image_url="data:${mime};base64,${b64}"
fi

build_payload() {
  python3 - "$prompt" "$image_url" "$model" <<'PY'
import json
import sys

prompt, image_url, model = sys.argv[1], sys.argv[2], sys.argv[3]
payload = {
    "model": model,
    "messages": [
        {
            "role": "user",
            "content": [
                {"type": "text", "text": prompt},
                {"type": "image_url", "image_url": {"url": image_url}},
            ],
        }
    ],
    "stream": False,
    "reasoning_effort": "none",
}
json.dump(payload, sys.stdout)
PY
}

payload="$(build_payload)"

curl -sS --max-time 180 \
  -X POST "$api" \
  -H 'Content-Type: application/json' \
  --data-binary "$payload"
