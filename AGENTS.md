# AGENTS.md

## 项目要求与注意事项
> 待用户完善。Agent 仅在获得用户许可后更新此部分。
- 待补充：技术栈限制
- 待补充：代码规范
- 待补充：目录约定
- 待补充：禁止事项
- 待补充：测试/构建/运行命令
- 待补充：交付标准

## 项目上下文
> 此部分由 Agent 自动维护，保持简短、准确、最新。
- 项目目的：为 Codex 等客户端提供模型请求中转，并保持 Responses API 的工具调用、推理和流式事件兼容。
- 技术栈与框架：Go 后端 + React/Rsbuild 前端，SQLite 本地存储，Docker/Compose 部署。
- 已完成：
  - 本地仓库 `/Users/david/workspace/new-api-server-src` 的分支 `codex-responses-parity` 已完成 Responses/Chat 兼容与原生 Responses 透传修复，最新部署提交为 `f398046`；
  - 线上 AMD64 容器 `new-api-demo` 运行 `new-api-demo:amd64`，最近部署标签为 `deploy-20261213-2248`；
  - 渠道 5「go」已将 `/v1/responses` 路由配置为上游 `/v1/responses` + `Native forwarding`，`/v1/chat/completions` 同样保持原生；
  - 线上验证：8443 状态接口返回 200，443 仅放行 `/new-api/v1/`（受保护接口返回 401 属预期），Codex 的 `/v1/responses` 流式请求持续返回 200。
  - 原生 Responses 图片流式转发已验证：经 443 入口携带 `input_image`，模型正确识别测试图中的 `CODEX 7319` 文字、几何形状及布局，SSE 正常完成并返回 200。
- 待办：
  - 观察 Codex 长会话、工具调用、namespace/custom/tool_search、图片及推理回放等边界场景；
  - 如需继续扩展，再评估 Claude/Gemini 同类兼容及原生入口 namespace 展开；
  - 清理服务器旧源码副本和过期 `amd64-prev-*` 镜像前需先确认回滚窗口；
  - CC Switch 中失效的旧供应商 `http` 仍指向 `127.0.0.1:18080`，应由用户改 IP 或删除。
- 关键决策/约束：
  - 本地仓库是唯一权威源码；无远端，每次代码改动先提交，再按手工流程部署并打 `deploy-*` 标签；
  - 线上源码副本 `/opt/new-api/source/new-api-source` 非 Git 仓库，部署文件为 `/opt/new-api/compose.amd64.yml`；
  - 渠道 5 的上游原生支持 Responses，不得再经过 `/v1/chat/completions` 转换；
  - 不读取、打印或外传 OpenCode key、new-api token、SSH 私钥及其他凭据；
  - 不改证书、数据库迁移、SSH 配置，不自行切换 CC Switch 模式或供应商；
  - 所有项目级依赖安装到项目虚拟环境或容器内，避免污染全局环境。
- 最后更新：2026-12-13
