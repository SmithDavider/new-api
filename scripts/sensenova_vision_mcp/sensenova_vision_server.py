#!/usr/bin/env python3
"""Vision-only MCP server. Describes local images via SenseNova with DeepSeek fallback."""

import base64
import json
import mimetypes
import os
import re
import sys
import urllib.error
import urllib.request
from datetime import datetime
from pathlib import Path

SERVER_NAME = "sensenova_vision"
SERVER_VERSION = "1.0.0"
PROTOCOL_VERSION = "2024-11-05"
DEFAULT_API = "https://token.sensenova.cn/v1"
DEFAULT_OUT = Path.home() / "Pictures" / "SensNova"
VISION_MODEL = "sensenova-6.8-flash-lite"
FALLBACK_VISION_MODEL = "DeepSeek-V4-Flash-Vision-Exp"
FALLBACK_API = "https://developer.amd.com.cn/radeon/api/v1"

PROMPTING_GUIDE = """
SenseNova Vision MCP

- Use `sensenova_describe_image` to recognize or describe an image.
- First try: `sensenova-6.8-flash-lite` via SenseNova.
- Fallback: `DeepSeek-V4-Flash-Vision-Exp` via the AMD GPU Cloud endpoint.
- Fallback is enabled only when `DEEPSEEK_VISION_API_KEY` is available to the MCP server.
- `image_source` accepts local paths, data URLs, or public http(s) image URLs.
- Local images are converted to Base64 Data URLs before calling the model.
- Supported local formats: JPG, JPEG, PNG, WebP (image/jpg, image/jpeg, image/png, image/webp).
""".strip()


def jsonrpc_response(rid, result):
    return {"jsonrpc": "2.0", "id": rid, "result": result}


def jsonrpc_error(rid, code, message, data=None):
    error = {"code": code, "message": message}
    if data is not None:
        error["data"] = data
    return {"jsonrpc": "2.0", "id": rid, "error": error}


def read_shell_export(name):
    zshrc = Path.home() / ".zshrc"
    if not zshrc.exists():
        return ""
    pattern = re.compile(r'^(?:export\s+)?' + re.escape(name) + r'\s*=\s*["\']?([^"\'#\s]+)')
    for line in zshrc.read_text(encoding="utf-8", errors="ignore").splitlines():
        match = pattern.match(line)
        if match:
            return match.group(1).strip()
    return ""


def get_primary_key():
    key = os.environ.get("SENSENOVA_API_KEY", "").strip()
    if key:
        return key
    return read_shell_export("SENSENOVA_API_KEY")


def get_fallback_key():
    key = os.environ.get("DEEPSEEK_VISION_API_KEY", "").strip()
    if key:
        return key
    return read_shell_export("DEEPSEEK_VISION_API_KEY")


def ensure_output_dir():
    out_dir = Path(os.environ.get("SENSENOVA_OUT_DIR", str(DEFAULT_OUT))).expanduser()
    out_dir.mkdir(parents=True, exist_ok=True)
    return out_dir


def image_to_data_url(path_text):
    if path_text.startswith(("http://", "https://", "data:image/")):
        return path_text
    path = Path(path_text).expanduser()
    if not path.exists() or not path.is_file():
        raise FileNotFoundError(f"图片不存在: {path}")
    suffix = path.suffix.lower()
    mime_map = {
        ".png": "image/png",
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".webp": "image/webp",
    }
    mime = mime_map.get(suffix) or mimetypes.guess_type(path.name)[0]
    if not mime or not mime.startswith("image/"):
        raise ValueError(f"不支持或无法识别的图片格式: {path}")
    encoded = base64.b64encode(path.read_bytes()).decode("ascii")
    return f"data:{mime};base64,{encoded}"


def unique_path(out_dir, mode):
    used = set(out_dir.iterdir()) if out_dir.exists() else set()
    for index in range(1000):
        candidate = out_dir / f"vision_{mode}_{datetime.now().strftime('%Y%m%d_%H%M%S')}_{''.join(chr(97 + i % 26) for i in range(index + 1))}.json"
        if candidate not in used:
            return candidate
    raise RuntimeError("无法生成唯一输出路径")


def chat_api_endpoint(base):
    base = (base or "").rstrip("/")
    if base.endswith("/chat/completions"):
        return base
    if base.endswith("/v1"):
        return f"{base}/chat/completions"
    return f"{base}/v1/chat/completions"


def call_url(api_key, url, payload):
    if not api_key:
        raise ValueError("API key is required")
    body = json.dumps(payload).encode("utf-8")
    request = urllib.request.Request(
        url,
        data=body,
        method="POST",
        headers={
            "Content-Type": "application/json",
            "Authorization": f"Bearer {api_key}",
        },
    )
    try:
        with urllib.request.urlopen(request, timeout=180) as response:
            return json.loads(response.read().decode("utf-8"))
    except urllib.error.HTTPError as exc:
        response_body = exc.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"HTTP {exc.code}: {response_body}") from exc
    except urllib.error.URLError as exc:
        raise RuntimeError(f"URL error: {exc}") from exc


def describe_image(args):
    prompt = str(args.get("prompt") or "").strip()
    image_source = str(args.get("image_source") or "").strip()
    if not prompt or not image_source:
        raise ValueError("prompt and image_source are required")
    save_result = bool(args.get("save_result", False))
    image_url = image_to_data_url(image_source)
    common_content = [
        {"type": "text", "text": prompt},
        {"type": "image_url", "image_url": {"url": image_url}},
    ]
    primary_key = get_primary_key()
    fallback_key = get_fallback_key()
    attempts = [
        {
            "model": VISION_MODEL,
            "url": chat_api_endpoint(os.environ.get("SENSENOVA_API", DEFAULT_API)),
            "api_key": primary_key,
            "payload": {"model": VISION_MODEL, "stream": False, "reasoning_effort": "none", "messages": [{"role": "user", "content": common_content}]},
        },
        {
            "model": FALLBACK_VISION_MODEL,
            "url": chat_api_endpoint(os.environ.get("DEEPSEEK_VISION_API_BASE", FALLBACK_API)),
            "api_key": fallback_key,
            "payload": {"model": FALLBACK_VISION_MODEL, "messages": [{"role": "user", "content": common_content}]},
        },
    ]
    failures = []
    for attempt in attempts:
        try:
            data = call_url(attempt["api_key"], attempt["url"], attempt["payload"])
            text = extract_text(data)
            if not text:
                text = json.dumps(data, ensure_ascii=False)
            if save_result:
                out_dir = ensure_output_dir()
                unique = unique_path(out_dir, "describe")
                unique.write_text(json.dumps({"ok": True, "via_model": attempt["model"], "description": text}, ensure_ascii=False, indent=2), encoding="utf-8")
                return str(unique)
            return text
        except Exception as exc:
            failures.append(f"{attempt['model']}: {exc}")
    raise RuntimeError("图片识别失败:\n" + "\n".join(failures))


def extract_text(data):
    if isinstance(data, str):
        return data
    if not isinstance(data, dict):
        return ""
    choices = data.get("choices")
    if choices:
        content = (choices[0] or {}).get("message", {}).get("content", "")
        if isinstance(content, list):
            return "".join(part.get("text", "") if isinstance(part, dict) else str(part) for part in content)
        return str(content)
    return str(data.get("content", ""))


def tool_spec():
    return [
        {
            "name": "sensenova_describe_image",
            "description": "Recognize or describe an image. Tries SenseNova vision first, then automatically falls back to DeepSeek Vision when available.",
            "inputSchema": {
                "type": "object",
                "properties": {
                    "image_source": {"type": "string", "description": "Local image path, data URL, or public http(s) URL."},
                    "prompt": {"type": "string", "description": "Question or recognition instruction."},
                    "save_result": {"type": "boolean", "description": "When true, save the recognition result to SENSENOVA_OUT_DIR and return the file path. Default is false and the description text is returned directly.", "default": False},
                },
                "required": ["image_source", "prompt"],
                "additionalProperties": False,
            },
        },
        {
            "name": "sensenova_vision_prompt_guide",
            "description": "Return concise usage guidance for image recognition and fallback.",
            "inputSchema": {
                "type": "object",
                "properties": {},
                "additionalProperties": False,
            },
        },
    ]


def handle_tool_call(name, args):
    if name == "sensenova_describe_image":
        return describe_image(args)
    if name == "sensenova_vision_prompt_guide":
        return PROMPTING_GUIDE
    raise ValueError(f"Unknown tool: {name}")


def handle_request(message):
    method = message.get("method")
    rid = message.get("id")
    params = message.get("params") or {}

    if method == "initialize":
        return jsonrpc_response(
            rid,
            {
                "protocolVersion": PROTOCOL_VERSION,
                "serverInfo": {"name": SERVER_NAME, "version": SERVER_VERSION},
                "capabilities": {"tools": {"listChanged": False}},
                "instructions": "Vision-only MCP. Use `sensenova_describe_image` for image recognition, with automatic DeepSeek fallback when configured.",
            },
        )
    if method == "tools/list":
        return jsonrpc_response(rid, {"tools": tool_spec()})
    if method == "tools/call":
        try:
            result = handle_tool_call(params.get("name"), params.get("arguments") or {})
            text = result if isinstance(result, str) else json.dumps(result, ensure_ascii=False)
            return jsonrpc_response(rid, {"content": [{"type": "text", "text": text}], "isError": False})
        except Exception as exc:
            return jsonrpc_response(rid, {"content": [{"type": "text", "text": str(exc)}], "isError": True})
    if method in {"notifications/initialized", "notifications/cancelled"}:
        return None
    if rid is not None:
        return jsonrpc_error(rid, -32601, f"Method not found: {method}")
    return None


def main():
    for line in sys.stdin:
        line = line.strip()
        if not line:
            continue
        try:
            response = handle_request(json.loads(line))
        except json.JSONDecodeError as exc:
            print(json.dumps(jsonrpc_error(None, -32700, f"Parse error: {exc}")), flush=True)
            continue
        if response is not None:
            print(json.dumps(response, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    main()
