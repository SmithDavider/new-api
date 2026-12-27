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
  - 本地仓库 `/Users/david/workspace/new-api-server-src` 的分支 `codex-responses-parity` 已完成 Responses/Chat 兼容与原生 Responses 透传修复，最新部署提交为 `5546f6a`；
  - 线上 AMD64 容器 `new-api-demo` 运行 `new-api-demo:amd64`（镜像 ID `9bdfa04316a7`，243 MB），最近部署标签为 `deploy-20261227-2135`；回滚标签为 `new-api-demo:amd64-prev-20261227-2042`（镜像 `3bb881fc5e7a`），旧回滚镜像暂保留；
  - 请求体链路已调整为 96 MiB：nginx `client_max_body_size=100663296`，new-api `MAX_REQUEST_BODY_MB=96`，容器内存上限提升到 1 GiB；
  - 请求体磁盘缓存已启用：阈值 8 MiB、最大 512 MiB、目录 `/data/cache`；
  - 请求体解压中间件（gzip/br/zstd）已补齐官方 zstd 解码器加固：8 MiB 最大窗口、受请求体上限约束的解码内存和单并发同步解码，并加入官方回归测试；
  - 已回移官方第一批 5 项修复：渠道缓存失败保护、reasoning 去重、JSON Schema 包装、图片 Base64/400 和渠道敏感配置/短 key 脱敏，并补充回归测试；
  - 已新增渠道 6「go-beam」专用于 `beam-contributor`（优先级 1）：使用 Advanced Custom `/v1/responses -> /v1/chat/completions` + `openai_responses_to_openai_chat_completions`，规避 OpenCode `/responses` 对仅工具调用 assistant 消息的 `messages[268].content` 400；渠道 5 保持不变；
  - 部署后验证：`beam-contributor` 非流式、流式及含 `function_call` assistant 历史的请求均返回 200 并命中渠道 6；渠道 5 `deepseek-v4.1-flashgo` 原生 Responses 返回 200；容器 `healthy`，`/new-api/api/status` 返回 200；
  - mihomo 的 `airport` provider 已配置 `proxy: DIRECT` 以打破订阅刷新循环；`Proxy` 为新加坡→日本→美国 fallback，`OpenCode` 为新加坡→日本→美国→DIRECT fallback，`opencode.ai` 走 `OpenCode` 专用组；健康检查每 60 秒请求 `https://opencode.ai/inference/go/v1/models` 并要求 HTTP 200；渠道 5 已实测 `/v1/responses` 返回 200；
  - 渠道 5「go」已将 `/v1/responses` 路由配置为上游 `/v1/responses` + `Native forwarding`，`/v1/chat/completions` 同样保持原生；
  - 公网入口已切换为 `https://smithdavider.cn:8443/new-api/v1`；Web UI 为 `https://smithdavider.cn:8443/new-api/`；
  - nginx 仅允许域名 `smithdavider.cn:8443`，使用 IP 或错误 Host 会被 `444`/TLS 握手拒绝；旧 443 明文入口已关闭，80 仅用于 ACME 和 HTTPS 跳转；
  - 证书由 acme.sh 使用 Let's Encrypt HTTP-01 管理，ECC 证书有效期至 2027-03-14，续期 cron 每 6 小时检查一次，续期后自动 reload nginx；
  - 线上验证：域名 HTTPS 证书校验通过，`/new-api/api/status` 返回 200，Codex `/v1/responses` SSE 返回 200 并正常输出；
  - 原生 Responses 图片流式转发已验证：经域名 HTTPS 入口携带 `input_image`，模型正确识别测试图中的 `CODEX 7319` 文字、几何形状及布局，SSE 正常完成并返回 200。
  - 域名根路径不再提供网页并返回 404；公开登录页 `/new-api/` 底部居中展示 `鄂ICP备2026075657号` 并链接 `http://beian.miit.gov.cn/`；
  - 安全守卫支持危险命令阻断、流式正文窗口检测、工具调用阻断、媒体 fail-closed、分范围规则、安全审计和 30 天自动清理；策略仅在 `SafetyPolicy` 成功保存到数据库后生效；
  - 线上已保存并启用 `SafetyPolicy`：危险命令 `block`、默认语义 `audit`、媒体 `audit`，`DangerousCommandPatterns` 已保存 42 条规则；图片请求直接转发并记录未审核媒体审计；
  - 入站只扫描当前用户轮次及其后的工具结果，不再重复扫描 Codex 历史消息；历史危险示例不会反复误拦，当前轮次命中会返回 `dangerous_command_blocked`；
  - GitHub 远端 `git@github.com:SmithDavider/new-api.git` 仅保留 `main` 分支，已同步本地代码与部署记录。
- 待办：
  - 继续评估官方其余高价值功能（Responses WebSocket、custom tools、Responses 错误/终帧恢复等），需另行确认后实施；
  - 观察 Codex 长会话、工具调用、namespace/custom/tool_search、图片及推理回放等边界场景；
  - 如需继续扩展，再评估 Claude/Gemini 同类兼容及原生入口 namespace 展开；
  - 清理服务器旧源码副本和过期 `amd64-prev-*` 镜像前需先确认回滚窗口；
  - 轮换旧阿里云 DNS 凭据并确认清理旧 acme.sh 备份；旧凭据不得再使用；
  - CC Switch 中失效的旧供应商 `http` 仍指向 `127.0.0.1:18080`，应由用户改 IP 或删除。
- 关键决策/约束：
  - 本地仓库是权威源码，并同步到 GitHub `git@github.com:SmithDavider/new-api.git` 的 `main` 分支（仅保留 `main`）；每次代码改动先提交，再按手工流程部署并打 `deploy-*` 标签，部署成功后同步文档并推送 `main`；
  - 线上源码副本 `/opt/new-api/source/new-api-source` 非 Git 仓库，部署文件为 `/opt/new-api/compose.amd64.yml`；
  - 渠道 5 的上游原生支持 Responses，不得再经过 `/v1/chat/completions` 转换；
  - 渠道 6「go-beam」专用于 `beam-contributor`：仅在渠道 6 使用 Responses→Chat 转换，渠道 5 继续原生 Responses 转发；
  - nginx 与 new-api 的请求体上限必须保持同步，当前均为 96 MiB；图片 Base64 会额外增加约 1/3 体积；
  - 大请求优先使用磁盘缓存，磁盘空间不足或缓存目录不可用时应先处理再提高上限；
  - mihomo 订阅 provider 必须直连拉取，业务代理使用地区组；`Proxy` 采用新加坡→日本→美国 fallback，`OpenCode` 额外以 DIRECT 兜底，三个地区组均为 url-test，健康检查超时 5 秒且不启用 lazy；
  - `opencode.ai` 规则指向专用 `OpenCode` 组，确保只有 OpenCode 流量允许在全代理故障时直连，其他 `MATCH,Proxy` 流量不绕代理；
  - 若 mihomo 出现 `upstream error: do request failed` / EOF，优先检查 `Proxy` 当前选择、地区组延迟和 provider 更新时间；
  - 安全策略必须以已保存的 `SafetyPolicy` 为准，代码默认值不得在未保存时主动拦截；
  - 当前 `media_policy=audit`，所有图片/文件均放行；如需阻断未审核媒体，将策略改为 `block_if_unscanned` 并配置兼容审核服务；
  - 公网不得再使用 IP、80 或 443 访问 API；正式入口固定为 `https://smithdavider.cn:8443/new-api/`；
  - 证书由 acme.sh 管理，80 入方向必须持续放行用于 HTTP-01 自动续期；
  - 备案 footer 位于 `web/src/features/auth/auth-layout.tsx`，随 new-api 前端镜像发布；
  - 本次 HTTPS 切换备份已按用户要求删除；
  - 2026-12-27 部署前临时数据库备份 `/opt/new-api/backup-deploy-20261227.db` 和构建日志 `/tmp/new-api-build-20261227.log` 已按用户要求删除；
  - 不读取、打印或外传 OpenCode key、new-api token、SSH 私钥及其他凭据；
  - 不改数据库迁移或 SSH 配置，不自行切换 CC Switch 模式或供应商；
  - 所有项目级依赖安装到项目虚拟环境或容器内，避免污染全局环境。
- 最后更新：2026-12-27
