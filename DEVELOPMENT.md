# JavBoss 开发者说明

以下命令使用 Bash，默认从仓库根目录执行。本地开发可以直接运行前后端，也可以用 [Docker](#docker-开发) 构建并启动完整应用。

## 开发环境

- 本地后端需要 Go 1.25.1 或更高版本。SQLite 驱动依赖 CGO，请启用 CGO 并安装 C 编译器。
- 前端和 CLI 使用 Node.js 24 和 npm。首次运行 `./scripts/cli.sh` 时，脚本会按需安装 CLI 依赖并构建 CLI。
- 下载媒体工具需要 `curl` 或 `wget`，解压时按平台使用 `unzip` 或 `tar`。处理 Linux 的 mpv AppImage 还需要 `binutils` 提供的 `readelf`。

### 媒体工具

| 工具 | 用途 | 获取方式 |
| --- | --- | --- |
| ffprobe | 探测视频格式、时长等媒体信息 | CLI 下载，Docker 镜像已内置 |
| FFmpeg | 生成缩略图、视频预览和流媒体转码 | 在「设置 → 工具」中安装，Docker 镜像已内置 |
| mpv | 本地播放、手动截图，也可用于生成缩略图 | CLI 下载 |

生成缩略图时优先使用 FFmpeg。macOS 和容器模式必须使用 FFmpeg。Windows 和非容器 Linux 找不到 FFmpeg 时可回退到 mpv。

本地可使用 mpv、浏览器或系统播放器。浏览器播放器也支持手动截图。Docker 部署默认使用浏览器播放器，需要本机 mpv 时可配置 [Client 模式](README.md#client-模式)。

## 快速启动

首次运行或媒体工具版本不匹配时，先下载当前平台的 ffprobe 和 mpv。以下以 Linux x86-64 为例。

```bash
./scripts/cli.sh download-dependencies linux-x86_64
./scripts/cli.sh dev both
```

平台参数可选 `linux-x86_64`、`windows-x86_64`、`macos-x86_64` 或 `macos-arm64`。省略平台参数可交互选择。下载结果保存在 `bin/<平台>/`。

启动后打开 [前端开发页面](http://localhost:5173)。CLI 会自动安装前端依赖。若端口已占用，以 Vite 输出的地址为准。

| 服务 | 默认地址 |
| --- | --- |
| Vite 前端 | `http://localhost:5173` |
| Go 开发服务器 | `http://localhost:17654` |
| Docker 本地应用 | `http://localhost:5174` |

## 本地开发

调试单个服务时，可在不同终端分别运行以下命令。

```bash
./scripts/cli.sh dev backend
./scripts/cli.sh dev frontend
```

[Vite 配置](web/vite.config.js) 默认将 API 请求代理到本机的 `17654` 端口。已有前端依赖时，可用 `SKIP_NPM_INSTALL=1 ./scripts/cli.sh dev frontend` 跳过安装，或直接在 `web/` 下运行 `npm run dev`。

要在本机调试容器模式的行为，可运行以下命令。它会为 Go 进程启用容器模式，仍使用本地工具和数据目录，不会启动 Docker 或创建挂载。

```bash
DOCKER_MODE=1 ./scripts/cli.sh dev backend
```

## Docker 开发

需要 Node.js、npm、Docker 和 Docker Compose 插件。前后端都在镜像内构建。CLI 使用 [compose.local.yaml](compose.local.yaml)，默认构建开发镜像 `javboss:local`。

**注意文件权限。** 宿主机根目录 `/` 以读写方式挂载到容器的 `/host`。实际访问权限取决于容器用户和宿主机文件权限。测试重命名、整理或删除时，请使用可丢弃的测试文件。

```bash
# 构建镜像并后台启动，重复执行会重新构建并按需更新容器
./scripts/cli.sh docker start

# 停止容器，保留容器和数据
./scripts/cli.sh docker stop
```

- 容器使用 host 网络，默认监听宿主机的 `5174` 端口。用 `JAVBOSS_DOCKER_PORT` 修改端口。
- CLI 默认使用当前用户的 UID 和 GID，要求 UID 非零。可用 `JAVBOSS_DOCKER_UID` 和 `JAVBOSS_DOCKER_GID` 指定运行用户和组。
- 默认将仓库下的 `docker-data/` 挂载到 `/app/data`。可用 `JAVBOSS_DOCKER_DATA_DIR` 指定其他目录。切换目录不会自动迁移本地 `data/` 或原 Docker 目录中的数据。

仅构建镜像可运行 `./scripts/cli.sh docker start --build-only`。更多参数见 `./scripts/cli.sh docker --help`。

## 项目架构

### 后端

后端使用 Go、Gin、GORM 和 SQLite。`cmd/server` 是应用入口，`cmd/javprovider` 用于独立调试元数据查询。

| 目录 | 职责 |
| --- | --- |
| `internal/api`、`internal/client` | HTTP API、静态资源服务与 Client 模式 |
| `internal/db`、`internal/models` | 数据访问、数据库迁移和模型定义 |
| `internal/directory` | 目录扫描、文件整理和视频关联 |
| `internal/jav` | `task` 管理刮削批次和处理步骤，`scrape` 查询元数据和下载封面，`translation` 翻译作品标题和系列名，`enrichment` 在后台补全资料 |
| `internal/video` | 媒体信息、预览、截图与缩略图、流媒体转码 |
| `internal/playback`、`internal/mpv` | 播放会话、观看时长和本地播放器集成 |
| `internal/download` | 下载调度、下载器和云盘客户端 |

服务端进程共享默认数据库 Store 和应用配置。[应用入口](cmd/server/main.go) 在启动依赖它们的服务前完成初始化，并通过应用上下文管理后台任务。退出时先取消上下文、等待翻译批次结束，再关闭应用数据库。桌面发布版使用单实例锁。

### 前端

前端使用 React、Vite、Tailwind 和 Zustand。以下路径相对 `web/src/`。

| 目录 | 职责 |
| --- | --- |
| `features/` | 各业务模块的组件、Hook 和 API |
| `shared/` | 独立于业务的 UI 和 Hook |
| `app/layout/`、`routes/` | 应用布局和页面组合 |
| `navigation/` | 已提交的查询、URL、历史导航和滚动恢复 |
| `query/` | 数据加载、查询结果、缓存失效和刷新 |
| `state/`、`store.js` | 跨视图共享的实体字段、状态和业务操作 |

浏览器扩展位于 `browser-extension/`，开发与打包工具位于 `scripts/cli/`。代码归属和修改约束见 [AGENTS.md](AGENTS.md)。

## 测试与验证

按改动范围运行对应检查。前端和 CLI 可在各自目录下运行 `npm ci` 安装锁定版本的依赖。

| 模块 | 执行目录 | 检查命令 |
| --- | --- | --- |
| Go 后端 | 仓库根目录 | `export GOCACHE="$(pwd)/.gocache" && go vet ./... && go test ./... && go build ./cmd/...` |
| 前端 | `web/` | `npm test && npm run lint && npm run format:check && npm run build` |
| CLI | `scripts/cli/` | `npm test && npm run build` |
| 浏览器扩展 | 仓库根目录 | `node --test browser-extension/tests/*.test.js` |

- 替换默认 Store 或共享配置的 Go 测试应串行执行。等待相关后台任务结束后，再恢复原值。
- 前端和扩展的浏览器测试建议使用 Chrome for Testing。将 `CHROME_BIN` 设为浏览器可执行文件的绝对路径。缺少浏览器或 Node.js 全局 `WebSocket` 时，部分用例会跳过，请检查测试摘要。
- CLI 的发布和安装脚本测试会用到 `zip`、`unzip` 和 PowerShell（`pwsh`）。完整检查流程见 [PR 工作流](.github/workflows/pr-checks.yml)。

## 构建与发布

在仓库根目录运行打包命令，需要安装 `zip`。生成的压缩包保存在 `release/`，重复打包会覆盖同名产物。

### 应用

先按快速启动中的步骤下载目标平台的媒体工具，并准备支持该平台的 CGO 编译器。构建 Windows 版本时，CLI 会使用 `CC` 指定的编译器或查找 `x86_64-w64-mingw32-gcc`。

```bash
./scripts/cli.sh release linux-x86_64 v0.1.0
```

将平台和版本号替换为目标值。CLI 会构建前后端并打包媒体工具及配置文件。上例生成 `release/javboss-v0.1.0-linux-x86_64.zip`。

### 浏览器扩展

```bash
./scripts/cli.sh release-browser-extension
```

版本号取自 [扩展清单](browser-extension/manifest.json)，产物为 `release/javboss-browser-extension-v<版本号>.zip`。
