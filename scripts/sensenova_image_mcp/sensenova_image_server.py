#!/usr/bin/env python3
"""SenseNova image MCP server using only Python stdlib JSON-RPC over stdio."""

import base64
import json
import mimetypes
import os
import re
import urllib.error
import urllib.request
import sys
from datetime import datetime
from pathlib import Path

SERVER_NAME = "sensenova_image"
SERVER_VERSION = "1.0.0"
PROTOCOL_VERSION = "2024-11-05"
DEFAULT_API = "https://token.sensenova.cn/v1"
DEFAULT_OUT = Path.home() / "Pictures" / "SensNova"
VISION_MODEL = "sensenova-6.8-flash-lite"
FALLBACK_VISION_MODEL = "DeepSeek-V4-Flash-Vision-Exp"
FALLBACK_API = "https://developer.amd.com.cn/radeon/api/v1"

PROMPTING_GUIDE = """
SenseNova Image MCP prompt guide

Text-to-image:
- Use `sensenova_generate_image`.
- Prefer concrete subject, scene, lighting, composition, camera style, and mood.
- Example: "一只海獭宝宝漂浮在平静海面上，柔和晨光，低角度写实摄影，水面有轻微涟漪".
- Recommended sizes: 2048x2048 for square, 2720x1536 for 16:9, 1536x2720 for 9:16.

Image-to-image:
- Use `sensenova_edit_image`.
- Say what to keep and what to change.
- Example: "保持人物姿势和表情不变，把背景替换成雪山清晨，光影自然".
- If using a local image, pass the absolute path; public http(s) URLs also work.

Image description:
- Use `sensenova_describe_image`.
- It first tries `sensenova-6.8-flash-lite` via SenseNova, then falls back to `DeepSeek-V4-Flash-Vision-Exp`.
- The fallback key must be available as `DEEPSEEK_VISION_API_KEY` in the MCP server environment.

Defaults:
- Output directory: ~/Pictures/SensNova.
- Format: png.
- Watermark: false.
- Image generation/edit API key comes from SENSENOVA_API_KEY.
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


def get_api_key():
    api_key = os.environ.get("SENSENOVA_API_KEY", "").strip()
    if api_key:
        return api_key
    zshrc = Path.home() / ".zshrc"
    if zshrc.exists():
        pattern = re.compile(r'^(?:export\s+)?SENSENOVA_API_KEY\s*=\s*["\']?([^"\'#\s]+)')
        for line in zshrc.read_text(encoding="utf-8", errors="ignore").splitlines():
            match = pattern.match(line)
            if match:
                return match.group(1).strip()
    raise RuntimeError("SENSENOVA_API_KEY 未设置；请设置环境变量或写入 ~/.zshrc")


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


def unique_path(out_dir, mode, image_format):
    ext = "jpg" if image_format == "jpeg" else image_format
    used = set(out_dir.iterdir()) if out_dir.exists() else set()
    for index in range(1000):
        candidate = out_dir / f"sensenova_{mode}_{datetime.now().strftime('%Y%m%d_%H%M%S')}_{''.join(chr(97 + i % 26) for i in range(index + 1))}.{ext}"
        if candidate not in used:
            return candidate
    raise RuntimeError("无法生成唯一输出路径")


def call_api(api_key, endpoint, payload):
    api = os.environ.get("SENSENOVA_API", DEFAULT_API).rstrip("/")
    url = f"{api}/{endpoint}"
    return call_url(api_key, url, payload)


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


def save_result(data, mode, image_format):
    out_dir = ensure_output_dir()
    saved = []
    for item in data.get("data", []):
        if item.get("url"):
            saved.append(item["url"])
            continue
        if item.get("b64_json"):
            path = unique_path(out_dir, mode, image_format)
            path.write_bytes(base64.b64decode(item["b64_json"]))
            saved.append(str(path))
    return saved


def describe_image(args):
    prompt = str(args.get("prompt") or "").strip()
    image_source = str(args.get("image_source") or "").strip()
    if not prompt or not image_source:
        raise ValueError("prompt and image_source are required")
    image_url = image_to_data_url(image_source)
    common_content = [
        {"type": "text", "text": prompt},
        {"type": "image_url", "image_url": {"url": image_url}},
    ]
    primary_key = get_api_key()
    fallback_key = os.environ.get("DEEPSEEK_VISION_API_KEY", "").strip() or read_shell_export("DEEPSEEK_VISION_API_KEY")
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
            choices = data.get("choices", []) if isinstance(data, dict) else []
            text = ""
            if choices:
                content = (choices[0] or {}).get("message", {}).get("content", "")
                if isinstance(content, list):
                    text = "".join(part.get("text", "") if isinstance(part, dict) else str(part) for part in content)
                else:
                    text = str(content)
            if not text and isinstance(data, dict) and data.get("content"):
                text = str(data.get("content"))
            if not text:
                text = json.dumps(data, ensure_ascii=False)
            out_dir = ensure_output_dir()
            unique = unique_path(out_dir, "describe", "txt")
            unique.with_suffix(".json").write_text(json.dumps({"ok": True, "via_model": attempt["model"], "description": text}, ensure_ascii=False, indent=2), encoding="utf-8")
            return str(unique.with_suffix(".json"))
        except Exception as exc:
            failures.append(f"{attempt['model']}: {exc}")
    raise RuntimeError("图片识别失败:\n" + "\n".join(failures))


def text_to_image(args):
    prompt = str(args.get("prompt") or "").strip()
    if not prompt:
        raise ValueError("prompt 不能为空")
    image_format = args.get("format", "png")
    payload = {
        "model": "sensenova-u1.5-lite",
        "prompt": prompt,
        "n": 1,
        "size": args.get("size", "auto"),
        "watermark": bool(args.get("watermark", os.environ.get("SENSENOVA_WATERMARK", "false").lower() == "true")),
        "prompt_extend": bool(args.get("prompt_extend", True)),
        "response_format": "b64_json",
        "output_format": image_format,
    }
    response = call_api(get_api_key(), "images/generations", payload)
    return save_result(response, "generate", image_format)


def edit_image(args):
    prompt = str(args.get("prompt") or "").strip()
    image_source = str(args.get("image_source") or "").strip()
    if not prompt or not image_source:
        raise ValueError("prompt 和 image_source 都不能为空")
    image_format = args.get("format", "png")
    payload = {
        "model": "sensenova-u1.5-lite",
        "images": [{"image_url": image_to_data_url(image_source)}],
        "prompt": prompt,
        "n": 1,
        "size": args.get("size", "auto"),
        "watermark": bool(args.get("watermark", os.environ.get("SENSENOVA_WATERMARK", "false").lower() == "true")),
        "prompt_extend": bool(args.get("prompt_extend", True)),
        "response_format": "b64_json",
    }
    response = call_api(get_api_key(), "images/edits", payload)
    return save_result(response, "edit", image_format)


def tool_spec():
    return [
        {
            "name": "sensenova_generate_image",
            "description": "Generate an image with SenseNova u1.5-lite official API. Default is no watermark.",
            "inputSchema": {
                "type": "object",
                "properties": {
                    "prompt": {"type": "string", "description": "Image generation prompt."},
                    "size": {"type": "string", "default": "auto", "description": "auto, 2048x2048, 2720x1536, 1536x2720, etc."},
                    "format": {"type": "string", "enum": ["png", "jpeg", "webp"], "default": "png"},
                    "watermark": {"type": "boolean", "default": False},
                    "prompt_extend": {"type": "boolean", "default": True},
                },
                "required": ["prompt"],
                "additionalProperties": False,
            },
        },
        {
            "name": "sensenova_edit_image",
            "description": "Edit an image with SenseNova u1.5-lite official API. Supports local paths and public URLs. Default is no watermark.",
            "inputSchema": {
                "type": "object",
                "properties": {
                    "image_source": {"type": "string", "description": "Local image path, data URL, or public http(s) URL."},
                    "prompt": {"type": "string", "description": "Edit instruction."},
                    "size": {"type": "string", "default": "auto"},
                    "format": {"type": "string", "enum": ["png", "jpeg", "webp"], "default": "png"},
                    "watermark": {"type": "boolean", "default": False},
                    "prompt_extend": {"type": "boolean", "default": True},
                },
                "required": ["image_source", "prompt"],
                "additionalProperties": False,
            },
        },
        {
            "name": "sensenova_describe_image",
            "description": "Describe or recognize an image. Tries SenseNova vision first, then automatically falls back to DeepSeek Vision when available.",
            "inputSchema": {
                "type": "object",
                "properties": {
                    "image_source": {"type": "string", "description": "Local image path, data URL, or public http(s) URL."},
                    "prompt": {"type": "string", "description": "Question or recognition instruction."},
                },
                "required": ["image_source", "prompt"],
                "additionalProperties": False,
            },
        },
        {
            "name": "sensenova_prompt_guide",
            "description": "Return concise prompt guidance for SenseNova image generation, editing, and description.",
            "inputSchema": {
                "type": "object",
                "properties": {},
                "additionalProperties": False,
            },
        },
    ]


def handle_tool_call(name, args):
    if name == "sensenova_generate_image":
        return text_to_image(args)
    if name == "sensenova_edit_image":
        return edit_image(args)
    if name == "sensenova_describe_image":
        return describe_image(args)
    if name == "sensenova_prompt_guide":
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
                "instructions": "SenseNova image generation, editing, and description tools. Description auto-falls back to DeepSeek Vision when enabled. Default is no watermark.",
            },
        )
    if method == "tools/list":
        return jsonrpc_response(rid, {"tools": tool_spec()})
    if method == "tools/call":
        try:
            result = handle_tool_call(params.get("name"), params.get("arguments") or {})
            content = [{"type": "text", "text": result if isinstance(result, str) else json.dumps(result, ensure_ascii=False)}]
            return jsonrpc_response(rid, {"content": content, "isError": False})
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


if __name__ == "__main__":
    import sys

    main()
