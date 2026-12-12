# SenseNova Vision MCP

This MCP is vision-only: it recognizes or describes images and does not generate images.

Tools:

- `sensenova_describe_image`: recognize or describe an image.
- `sensenova_vision_prompt_guide`: usage guidance.

By default `sensenova_describe_image` returns the recognition text directly. Set `save_result: true` to write a JSON result file under `SENSENOVA_OUT_DIR` and return the file path instead.

## Environment startup

The MCP server resolves API keys in this order:

1. Codex `env_vars` forwards `SENSENOVA_API_KEY` and `DEEPSEEK_VISION_API_KEY` when available.
2. The MCP process environment is checked first by the server code.
3. If a key is still missing, the server reads `export VAR=...` lines from `~/.zshrc` as a local startup fallback.

This means new Codex sessions do not stop working just because the desktop app did not inherit your shell exports.

## Supported image inputs

`image_source` accepts:

- A public image URL, passed through as `image_url.url`.
- A local file path, converted internally to a Base64 Data URL before calling the model.
- An existing `data:image/...;base64,...` Data URL, passed through directly.

Supported local formats are `JPG`, `JPEG`, `PNG`, and `WebP`. The MIME types used are `image/jpg`, `image/jpeg`, `image/png`, and `image/webp`.

## Models

- Primary: `sensenova-6.8-flash-lite` via SenseNova
  - Base: `https://token.sensenova.cn/v1`
- Fallback: `DeepSeek-V4-Flash-Vision-Exp` via AMD GPU Cloud
  - Base: `https://developer.amd.com.cn/radeon/api/v1`

When the primary model fails, the server automatically tries the fallback model.

Fallback is implemented in `describe_image()`: it loops through `[sensenova-6.8-flash-lite, DeepSeek-V4-Flash-Vision-Exp]`. Each candidate is called through `/v1/chat/completions` with the same local image converted to a `data:image/...;base64,...` URL. The loop continues to the next model when the API call raises an HTTP/URL/JSON error or returns empty text. The result JSON always records the model that actually answered as `via_model`, so you can tell which provider handled the request.

Verified on 2026-09-14:

- `sensenova-6.8-flash-lite` described a chart successfully.
- Forcing the primary endpoint to fail automatically used `DeepSeek-V4-Flash-Vision-Exp` instead, and the saved JSON showed `"via_model": "DeepSeek-V4-Flash-Vision-Exp"`.

## Environment variables

Required for primary SenseNova vision:

```bash
export SENSENOVA_API_KEY="sk-你的key"
```

Optional, enables DeepSeek fallback:

```bash
export DEEPSEEK_VISION_API_KEY="你的deepseek-key"
```

Optional overrides:

```bash
export SENSENOVA_API="https://token.sensenova.cn/v1"
export DEEPSEEK_VISION_API_BASE="https://developer.amd.com.cn/radeon/api/v1"
export SENSENOVA_OUT_DIR="$HOME/Pictures/SensNova"
```

## Local test

```bash
printf '%s\n' '{"jsonrpc":"2.0","id":1,"method":"tools/list"}' | \
  /Users/david/.codex/mcp/sensenova_vision_server.py
```

The generation/edit MCP remains separate at:

```bash
/Users/david/.codex/mcp/sensenova_image_server.py
```
