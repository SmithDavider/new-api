# SenseNova Image MCP

This MCP server exposes two image tools for Codex:

- `sensenova_generate_image`: text-to-image.
- `sensenova_edit_image`: image-to-image.
- `sensenova_prompt_guide`: returns prompting guidance.

API:

- Text-to-image: `POST https://token.sensenova.cn/v1/images/generations`
- Image-to-image: `POST https://token.sensenova.cn/v1/images/edits`

Authentication:

```bash
export SENSENOVA_API_KEY="sk-你的key"
echo 'export SENSENOVA_API_KEY="sk-你的key"' >> ~/.zshrc
source ~/.zshrc
```

Defaults:

- Output directory: `~/Pictures/SensNova`.
- Format: `png`.
- Watermark: `false`.
- `prompt_extend`: `true`.

Prompting tips:

- Text-to-image: include subject, scene, lighting, composition, camera style, and mood.
- Image-to-image: say what to keep and what to change.
- Size examples: `2048x2048`, `2720x1536`, `1536x2720`.

Local files:

```bash
/Users/david/.codex/mcp/sensenova_image_server.py
```
