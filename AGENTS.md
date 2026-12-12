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
- 项目目的：个人中转站，实际运行在 Docker Desktop（compose 项目 `extra`）。
- 技术栈与框架：Go 后端 + React/Rsbuild 前端，SQLite 本地存储。
- 已完成：
  - 生成 `vendor/`（290MB，已被 .gitignore 忽略）后用仓库 `Dockerfile` 多阶段构建出自建镜像 `new-api-demo:latest`；
  - compose 项目 `extra` 的 `new-api` 服务已切到自建镜像，容器名 `new-api-demo`；
  - 线上验证：直连 3000、经 nginx 8443 均返回 HTTP 200 且 healthy，数据无丢；
  - 因重建后密码不匹配，重置了 `admin` 登录密码（凭据仅保存在本地环境，不写入仓库）；
  - 本地调用 CC Switch 图片识别链路已验证。
- 待办：
  - 如需开机自启，补 launchd 配置；
  - 完成 `context.md` 与项目级 AGENTS.md 的最终合并确认。
- 关键决策/约束：
  - `new-api-source` 使用独立 Git 仓库管理，默认分支 `main`，不再纳入 `Extra` 根仓库；
  - 线上部署文件：`/Users/book/Workspace/Extra/docker-compose.yml`（改动前已备份 `.bak-*`）；
  - 数据目录：`/Users/book/Workspace/Extra/new-api-data`，容器内存上限 `512M`；
  - Docker 构建不联网下载 Go 依赖，使用 `vendor/`；
  - 本机无 Go/Bun/Node，构建全部在容器内完成；重建命令：
    `docker build --platform linux/arm64 -t new-api-demo:latest .`（需 `vendor/` 已生成）；
  - 网络：Docker Hub 按 tag 拉取会卡住，按 digest 拉取可走已配置镜像源；容器内可达
    `goproxy.cn` / `registry.npmmirror.com`，`registry-1.docker.io` 不可达；
  - `new-api` 的 service 名不可改：nginx 反代写死 `http://new-api:3000`，容器名改动不影响该网络别名；
  - 自建镜像相对上游的唯一改动：修复 `model/channel.go` 中 `ChannelInfo.Scan` 未处理 string（SQLite json 列返回 string）导致 `channel_info` 读不出来的 bug。

- 最后更新：2026-11-14
