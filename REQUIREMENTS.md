# REQUIREMENTS

本文档是源码包的依赖与构建说明。`vendor/`、`web/node_modules/` 等依赖目录未随源码打包，首次构建需要联网下载依赖。

## 环境要求

| 组件 | 版本要求 | 用途 |
| --- | --- | --- |
| Go | 1.25.1+（Docker 构建使用 1.26.1） | 后端编译与运行 |
| Node.js | 24.10.0（见 `web/.node-version`） | web 工具链参考版本 |
| Bun | 1.x | web 依赖安装与构建 |
| npm | 随 Node.js 安装 | Electron 桌面端（可选） |
| Docker + Docker Compose | 任意新版 | 可选容器部署 |

## 后端（Go）

1. 复制环境变量模板并按需修改：

   ```bash
   cp .env.example .env
   ```

2. 下载 Go 依赖（源码包不包含 `vendor/`）：

   ```bash
   go mod download
   ```

3. 构建：

   ```bash
   go build -ldflags "-s -w -X 'github.com/QuantumNous/new-api/common.Version=$(cat VERSION)'" -o new-api
   ```

4. 运行：

   ```bash
   ./new-api
   ```

开发模式可直接 `go run main.go`。默认使用 SQLite，数据库默认为 `one-api.db`，可通过 `SQLITE_PATH` 覆盖。

`go.mod` 通过 `replace` 引用本地 `relaykit` 子模块，保持 `relaykit/` 目录存在即可，首次构建会自动解析其依赖。

后端测试：

```bash
go test ./...
```

## 前端（web/）

1. 使用 `bun.lock` 安装锁定版本依赖：

   ```bash
   cd web
   bun install --frozen-lockfile
   ```

2. 生产构建：

   ```bash
   cd web
   DISABLE_ESLINT_PLUGIN='true' VITE_REACT_APP_VERSION=$(cat ../VERSION) bun run build
   ```

   产物输出到 `web/dist`。后端 `main.go` 通过 `//go:embed web/dist` 嵌入前端资源，因此生产构建后端前必须先构建前端。

3. 开发与检查：

   ```bash
   cd web
   bun run dev
   bun run typecheck
   bun run lint
   bun run test
   ```

## Electron 桌面端（可选）

```bash
cd electron
npm ci
npm run build   # 或 build:mac / build:win / build:linux
```

## Docker（可选）

本机未安装 Go/Bun/Node 时可直接使用容器构建：

```bash
docker compose -f docker-compose.sqlite.yml up -d --build
```

`Dockerfile` 是多阶段构建，首次构建需要联网安装 Go 模块与 web 依赖。

## 未随源码包包含的内容

- `vendor/`：Go 依赖目录，请用 `go mod download` 获取。
- `web/node_modules/`、`electron/node_modules/`：前端依赖目录。
- `web/dist/`：前端构建产物。
- `.gocache/`、`.gomodcache/`、`logs/`、数据库文件（`*.db` 等）：本地缓存与运行数据。
- `.env`：本地环境变量；仅提供 `.env.example` 模板。
