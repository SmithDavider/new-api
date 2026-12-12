#!/usr/bin/env python3
"""Call SenseNova official image API and vision API with fallback.

Environment variables:
  SENSENOVA_API_KEY   required for text-to-image, image-to-image, and SenseNova vision
  SENSENOVA_API       optional base URL, default https://token.sensenova.cn/v1
  DEEPSEEK_VISION_API_KEY optional fallback vision key
  DEEPSEEK_VISION_API_BASE optional fallback base URL, default https://developer.amd.com.cn/radeon/api/v1
  SENSENOVA_OUT_DIR   optional output directory, default ~/Pictures/SensNova
"""
import argparse
import base64
import json
import mimetypes
import os
import urllib.error
import urllib.request
from pathlib import Path

DEFAULT_API = "https://token.sensenova.cn/v1"
DEFAULT_OUT = str(Path.home() / "Pictures/SensNova")
VISION_MODEL = "sensenova-6.8-flash-lite"
FALLBACK_VISION_MODEL = "DeepSeek-V4-Flash-Vision-Exp"
FALLBACK_API = "https://developer.amd.com.cn/radeon/api/v1"


def to_image_url(src: str) -> str:
    if src.startswith(("http://", "https://", "data:image/")):
        return src
    path = Path(src).expanduser()
    if not path.exists() or not path.is_file():
        raise FileNotFoundError(f"图片不存在: {path}")
    suffix = path.suffix.lower()
    mime_map = {".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp"}
    mime = mime_map.get(suffix) or mimetypes.guess_type(path.name)[0]
    if not mime or not mime.startswith("image/"):
        raise ValueError(f"不支持或无法识别的图片格式: {src}")
    b64 = base64.b64encode(path.read_bytes()).decode()
    return f"data:{mime};base64,{b64}"


def build_payload(args):
    base = {
        "model": "sensenova-u1.5-lite",
        "prompt": args.prompt,
        "n": args.n,
        "size": args.size,
        "watermark": args.watermark,
        "response_format": args.response_format,
        "output_format": args.format,
    }
    if args.mode == "edit":
        base["images"] = [{"image_url": to_image_url(args.image_src)}]
        base.pop("output_format", None)
    return base


def chat_api_endpoint(base: str) -> str:
    base = base.rstrip("/")
    if base.endswith("/chat/completions"):
        return base
    if base.endswith("/v1"):
        return f"{base}/chat/completions"
    return f"{base}/v1/chat/completions"


def vision_chat_payload(image_src: str, prompt: str) -> dict:
    return {
        "messages": [
            {
                "role": "user",
                "content": [
                    {"type": "text", "text": prompt},
                    {"type": "image_url", "image_url": {"url": to_image_url(image_src)}},
                ],
            }
        ]
    }


def post_json(url, api_key, payload, timeout):
    req = urllib.request.Request(
        url,
        data=json.dumps(payload).encode(),
        method="POST",
        headers={
            "Content-Type": "application/json",
            "Authorization": f"Bearer {api_key}",
        },
    )
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            return json.loads(resp.read().decode())
    except urllib.error.HTTPError as e:
        body = e.read().decode(errors="replace")
        raise RuntimeError(f"HTTP {e.code}: {body}") from e
    except urllib.error.URLError as e:
        raise RuntimeError(f"URL error: {e}") from e


def call_api(args):
    api_key = os.environ.get("SENSENOVA_API_KEY")
    if args.dry_run:
        api = os.environ.get("SENSENOVA_API", DEFAULT_API)
    else:
        if not api_key:
            raise SystemExit("错误: 请设置环境变量 SENSENOVA_API_KEY")
        api = os.environ.get("SENSENOVA_API", DEFAULT_API)
    endpoint = "images/edits" if args.mode == "edit" else "images/generations"
    url = f"{api.rstrip('/')}/{endpoint}"
    payload = build_payload(args)
    if args.dry_run:
        print(json.dumps(payload, ensure_ascii=False, indent=2))
        return None
    return post_json(url, api_key, payload, args.timeout)


def extract_chat_text(data):
    if isinstance(data, str):
        return data
    choices = data.get("choices") if isinstance(data, dict) else None
    if choices:
        choice = choices[0] or {}
        message = choice.get("message") or {}
        content = message.get("content", "")
        if isinstance(content, list):
            parts = []
            for part in content:
                if isinstance(part, str):
                    parts.append(part)
                elif isinstance(part, dict) and part.get("text"):
                    parts.append(part["text"])
            return "".join(parts)
        return str(content)
    return json.dumps(data, ensure_ascii=False)


def describe_image(args):
    primary_key = os.environ.get("SENSENOVA_API_KEY")
    if not args.dry_run and not primary_key:
        raise SystemExit("错误: 请设置环境变量 SENSENOVA_API_KEY")
    primary = {
        "model": VISION_MODEL,
        "stream": False,
        "reasoning_effort": "none",
        "messages": [
            {
                "role": "user",
                "content": [
                    {"type": "text", "text": args.prompt},
                    {"type": "image_url", "image_url": {"url": to_image_url(args.image_src)}},
                ],
            }
        ],
    }
    fallback_key = os.environ.get("DEEPSEEK_VISION_API_KEY")
    fallback = vision_chat_payload(args.image_src, args.prompt)
    attempts = [
        ("sensenova", VISION_MODEL, chat_api_endpoint(os.environ.get("SENSENOVA_API", DEFAULT_API)), primary_key, primary),
        ("deepseek", FALLBACK_VISION_MODEL, chat_api_endpoint(os.environ.get("DEEPSEEK_VISION_API_BASE", FALLBACK_API)), fallback_key, fallback),
    ]
    failures = []
    for provider, model, url, api_key, payload in attempts:
        if args.dry_run:
            print(json.dumps({"provider": provider, "model": model, "url": url, "payload": payload}, ensure_ascii=False, indent=2))
            continue
        try:
            data = post_json(url, api_key, payload, args.timeout)
            text = extract_chat_text(data)
            result = {"ok": True, "via_model": model, "description": text}
            out_dir = Path(args.out_dir)
            out_dir.mkdir(parents=True, exist_ok=True)
            path = out_dir / f"sensenova_describe_{int(os.times().elapsed * 1000)}.json"
            path.write_text(json.dumps(result, ensure_ascii=False, indent=2), encoding="utf-8")
            print(path)
            return
        except Exception as e:
            failures.append(f"{provider}/{model}: {e}")
    raise SystemExit("图片识别失败:\n" + "\n".join(failures))


def save_results(args, data):
    if data is None:
        return []
    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    results = []
    items = data.get("data", [])
    for i, item in enumerate(items):
        if args.response_format == "b64_json" and item.get("b64_json"):
            ext = args.format
            if ext == "jpeg":
                ext = "jpg"
            path = out_dir / f"sensenova_{args.mode}_{i}.{ext}"
            path.write_bytes(base64.b64decode(item["b64_json"]))
            results.append(str(path))
        elif item.get("url"):
            results.append(item["url"])
    return results


def main():
    parser = argparse.ArgumentParser(description="SenseNova u1.5-lite image CLI")
    group = parser.add_mutually_exclusive_group(required=True)
    group.add_argument("--generate", action="store_true", help="text-to-image")
    group.add_argument("--edit", help="image-to-image: path or URL of source image")
    group.add_argument("--describe", help="recognize/describe image; path or URL")
    parser.add_argument("prompt", help="prompt or edit instruction")
    parser.add_argument("--size", default="auto")
    parser.add_argument("--n", type=int, default=1)
    parser.add_argument("--format", default="png", choices=["png", "jpeg", "webp"])
    parser.add_argument("--watermark", action="store_true", help="enable watermark (default off)")
    parser.add_argument("--response-format", default="b64_json", choices=["b64_json", "url"])
    parser.add_argument("--out-dir", default=os.environ.get("SENSENOVA_OUT_DIR", DEFAULT_OUT))
    parser.add_argument("--timeout", type=int, default=180)
    parser.add_argument("--dry-run", action="store_true", help="only print request")
    args = parser.parse_args()

    if args.describe:
        args.image_src = args.describe
        describe_image(args)
        return

    if args.edit:
        args.mode = "edit"
        args.image_src = args.edit
    else:
        args.mode = "generate"
        args.image_src = None

    data = call_api(args)
    results = save_results(args, data)
    if results:
        print("\n".join(results))


if __name__ == "__main__":
    main()
