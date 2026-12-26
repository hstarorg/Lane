# Lane 系统架构与技术选型规范

> **产品需求基准**：[prd.md](../prd.md) —— 面向单人自托管的项目部署与发布平台（核心模型：**`Project`（项目）→ `Release`（5 步发布快照）→ `Target`（Docker Compose / Kubernetes 部署目标，支持本机自动内建与远端反向 Agent）**，配合数据库级在线会话即时踢人）。
> **交付形态**：前后端 + Agent 同仓同二进制（Single-Binary，`CGO_ENABLED=0`），默认启动控制面 Server（自动探测本机 Docker / K8s 内置目标），传 `-agent` 参数即作为远端反向连接 Agent 运行，统一通过根级 `Makefile` 编排构建。
> **选型背景备查**：各项技术的横向对比与取舍依据归档于 [decisions.md](./decisions.md)。

---

## 一、技术栈定案

### 1.1 后端技术栈

| 领域 | 选定技术 / 模块 | 说明 |
| :--- | :--- | :--- |
| **语言与编译** | Go `1.27+` (`github.com/hstarorg/lane`) | `CGO_ENABLED=0` 静态编译；根 `go.mod` 使用 `ignore` 屏蔽 `web/node_modules` 与 `tests/e2e/node_modules` |
| **HTTP 框架** | `github.com/labstack/echo/v5` | 标准 `net/http` 底座；统一 `func(c *echo.Context) error` 错误返回、内置 `DefaultHTTPErrorHandler` 与 `StartConfig` 优雅停机 |
| **配置与日志** | Go 标准库 (`flag` + `os.Getenv` + `log/slog`) | 单一 `-db` 连接串自动识别双库；支持 `-agent` 模式切换；构建元信息复用 `runtime/debug.ReadBuildInfo` |
| **参数校验** | `github.com/go-playground/validator/v10` | 挂载至 Echo `Validator`，提取 `json` tag 作为报错字段名 |
| **数据库驱动** | `modernc.org/sqlite` + `github.com/jackc/pgx/v5` | 默认支持**纯 Go 免 CGO SQLite（单文件开箱即用）**与**PostgreSQL（`postgres://` URL）**双库 |
| **数据查询客户端** | `github.com/uptrace/bun` (`sqlitedialect` / `pgdialect`) | 基于标准 `*sql.DB`，SQL-First 零隐式魔法；业务 `Service` 直持 `*bun.DB` 查询，不设冗余 Repository/DAL 层 |
| **Schema 迁移** | `github.com/pressly/goose/v3` (`NewProvider` API) | **严禁 `AutoMigrate`**；在 `internal/db/migrations/{sqlite,postgres}` 独立维护两套显式 SQL |
| **认证与在线会话** | 单主人账号 + 标准库 `sessions` 表 | 无多用户/RBAC 包袱；`crypto/rand.Text()` + `SHA-256` 落库（标准 6 列会话字段，登出/踢人直接 `DELETE`，访问与安全事件记入 `slog`）；Web 走 `HttpOnly; SameSite=Lax` Cookie（`Secure` 按请求实际 HTTPS 动态判定） |
| **密码学** | `golang.org/x/crypto` + 标准库 `crypto/cipher` | Argon2id 密码哈希（恒定时间比对）；AES-256-GCM 加密项目的机密环境变量（Secrets） |
| **实时流与反向通道** | Go 标准库 `net/http`（SSE + HTTP Long-Polling） | **零第三方 WebSocket 依赖**：Release 分步实时日志采用标准库 SSE（`http.ResponseController.Flush()`）；远端 `lane -agent` 反向连接采用纯标准 HTTP/HTTPS 长轮询心跳与事件回传（`/api/v1/agent/poll` Hold ~25s 零延迟下发指令 + `/api/v1/agent/events` 批量回传步骤日志与捎带取消信号） |

### 1.2 前端与构建工具链

| 领域 | 选定技术 / 模块 | 说明 |
| :--- | :--- | :--- |
| **包管理与构建** | `pnpm` (`12.x`) + `Vite 8` (Rolldown) | 前端工程位于 `web/`，生产产物输出至标准 `web/dist` 并由 `web/embed_prod.go` 原地零拷贝嵌入 |
| **UI 与语言** | `React 19` + `TypeScript` | 函数式组件与严格类型检查 |
| **前端路由** | `react-router` (`Data Mode`) | 使用 `createBrowserRouter` + `<RouterProvider>`，输出 100% 纯静态 SPA |
| **样式与组件** | `Tailwind CSS v4` (`@tailwindcss/vite`) + `shadcn/ui` (**Base UI**) | 零 Tailwind 配置文件；基于 `@base-ui/react`（`style: "base-nova"`）与 `lucide-react` 图标，组件按需添加 |
| **统一编排** | GNU Make（兼容 macOS 自带 `GNU Make 3.81`） | 根级 `Makefile` 统一管理依赖、开发联调、测试、静态检查与跨平台单二进制打包 |

---

## 二、前后端与反向 Agent 一体化运行架构

```mermaid
flowchart LR
    subgraph PROD["生产态：同二进制双模式 (bin/lane)"]
        BrowserP["主人浏览器"] -->|"/api/v1/* (REST / SSE)\n/* (前端 SPA 页面)"| EchoProd["Lane Server (Go Echo v5 :8080)"]
        RemoteAgent["远端主机 / K8s 集群\nbin/lane -agent"] -->|"主动外连 HTTP / HTTPS 长轮询\n/api/v1/agent/{poll,events} (Bearer Token)"| EchoProd
        EchoProd -->|"/api/v1/*"| FeatLayer["internal/feature/{auth,target,project,release}"]
        FeatLayer -->|"本机内置目标直调 / 远端隧道转发"| ProviderLayer["internal/provider (compose / k8s / tunnel)"]
        EchoProd -->|"非 /api 路径"| EmbeddedUI["embed.FS (web/dist 原地嵌入)"]
    end

    subgraph DEV["开发态：热重载联调 (make dev)"]
        BrowserD["浏览器 (:5173)"] -->|"HMR 热更新"| ViteDev["Vite 8 Dev Server (:5173)"]
        ViteDev -->|"同源 Proxy: /api/*"| EchoDev["Go Echo v5 (:8080)\n(!embed 模式秒级编译)"]
    end
```

### 关键运行边界规则
1. **原地零拷贝嵌入解耦**：通过 `web/embed_prod.go`（`//go:build embed`，`//go:embed all:dist`）与 `web/embed_dev.go`（`//go:build !embed`，返回 `nil`）分离编译，由 `cmd/lane` 将 `fs.FS` 注入 `internal/server`。日常开发与 `go test ./...` 无需生成 `web/dist` 即可直接通过；生产构建零文件复制、不污染 `internal/` 源码目录。
2. **本机内置目标与远端 Agent 同构执行**：
   - Server 启动时自动检测宿主机 `/var/run/docker.sock`（激活内置 `local-docker` 目标）与 K8s In-Cluster 环境（激活内置 `local-k8s` 目标），单机/单集群部署无需额外部署 Agent，直接在进程内调用 `internal/provider` 执行器；
   - 跨机/跨集群场景使用同一二进制 `lane -agent -token <token>`（自包含编码 `{server_url, secret}`，支持 `-server` 可选覆盖）主动通过标准 HTTP/HTTPS 外连 `/api/v1/agent/poll`（长轮询心跳与指令拉取）与 `/api/v1/agent/events`（步骤日志上报与取消信号同步），免除反向代理 WebSocket `Upgrade` 配置，远端无需开放任何入站端口。
3. **路由与缓存分级铁律（同时覆盖 `GET` 与 `HEAD`）**：
   - `/api/*`、`/healthz`、`/readyz` 未命中路由时直接返回标准 **JSON 404**，绝不回退为 `index.html`；
   - `/assets/*` 带内容哈希的静态文件命中时返回 `Cache-Control: public, max-age=31536000, immutable`；**未命中时直接返回 404**（禁止回退 `index.html`，防止发版后旧 chunk 被永久错误缓存）；
   - `/`、`/index.html` 与其余前端路由统一通过 `c.FileFS` 返回 `index.html` 并设置 `Cache-Control: no-cache`（避免 `http.FileServerFS` 对 `/index.html` 触发 `301` 重定向）。

---

## 三、全栈模块化架构与目录结构规范

### 3.1 后端依赖拓扑（`cmd/lane` 顶层装配 + 平行正交 `feature/` + 零业务依赖底座）

`internal/` 第一级严格固定为 **5 个零业务依赖的技术底座包（`errs`、`crypto`、`db`、`provider`、`server`）** 与 **1 个统一承载垂直业务切片的 `feature/` 分区**：
- **彻底单向底座**：路由注册与模式分流（Server 模式 vs `-agent` 模式）均由最顶层 `cmd/lane/main.go` 完成，**`internal/server` 及所有技术底座包均不导入任何 `internal/feature/*`**；
- **业务切片正交**：`feature/{auth, target, project, release}` 彼此平行独立、互不横向耦合（除基础身份认证 `auth` 中间件外，本机执行与远端 Agent 隧道调度统一通过 `internal/provider` 底座交互，共享数据统一通过 `internal/db` 交互）。

```mermaid
flowchart TD
    CMD["cmd/lane\n(唯一入口: 默认启动 Server 装配底座与 feature/*；传 -agent 则直接启动反向 Agent)"]

    CMD --> FEAT_RELEASE["internal/feature/release\n(handler.go + service.go + runner.go + logstream.go)"]
    CMD --> FEAT_PROJECT["internal/feature/project\n(handler.go + service.go)"]
    CMD --> FEAT_TARGET["internal/feature/target\n(handler.go + service.go)"]
    CMD --> FEAT_AUTH["internal/feature/auth\n(handler.go + service.go + middleware.go)"]
    CMD --> SERVER["internal/server\n(纯 HTTP 引擎底座: Echo / 边界限流超时 / 探针 / SPA，零 feature 导入)"]
    CMD --> PROVIDER["internal/provider\n(执行驱动与反向隧道底座: compose / k8s / tunnel)"]
    CMD --> WEB["web\n(DistFS 静态资源原地嵌入桥接)"]

    FEAT_RELEASE --> FEAT_AUTH
    FEAT_PROJECT --> FEAT_AUTH
    FEAT_TARGET --> FEAT_AUTH

    FEAT_RELEASE --> PROVIDER
    FEAT_PROJECT --> PROVIDER
    FEAT_TARGET --> PROVIDER

    FEAT_RELEASE --> DB["internal/db\n(数据库底座: *bun.DB / 双库迁移 / 错误转换 / table_*.go 表结构)"]
    FEAT_PROJECT --> DB
    FEAT_TARGET --> DB
    FEAT_AUTH --> DB
    SERVER --> DB

    FEAT_RELEASE --> CRYPTO["internal/crypto\n(叶子包: AES-256-GCM / Argon2id)"]
    FEAT_PROJECT --> CRYPTO
    FEAT_AUTH --> CRYPTO

    SERVER -.-> ERRS["internal/errs\n(叶子包: 统一业务语义错误码)"]
    FEAT_RELEASE -.-> ERRS
    FEAT_PROJECT -.-> ERRS
    FEAT_TARGET -.-> ERRS
    FEAT_AUTH -.-> ERRS
    DB -.-> ERRS
```

### 3.2 各部分职责与核心工程铁律

1. **纯净 HTTP 引擎外壳（`internal/server`）**：
   - **零业务反向依赖，永远保持精简（仅 `server.go` + `spa.go` 两个实现文件）**。负责创建 Echo v5 实例、注册全局中间件（含 `BodyLimit` 请求体限流）、内置 `DefaultHTTPErrorHandler`、系统探针（`/healthz`、`/readyz`、`/api/v1/info`）、`ReadHeaderTimeout` 慢连接防护（**不设短全局 `WriteTimeout`**，以免掐断长连接 SSE 日志流与 Agent HTTP 长轮询连接），以及接收 `uiFS fs.FS` 托管 SPA。
   - **默认安全（Secure-by-Default）装配**：由顶层 `cmd/lane/main.go` 挂载 `auth` 鉴权中间件派生受保护路由组并注册各业务切片，新增业务特性无需修改 `internal/server`。
2. **垂直业务切片区（`internal/feature/{auth, target, project, release}`）**：
   - **切片间正交独立**：禁止业务切片之间横向互相导入。
   - **切片内高内聚**：同包下拆分 `handler.go`（Echo 路由注册、本包私有 DTO）与 `service.go`（**严禁导入 `echo` 或接收 `*echo.Context`**，直持 `*bun.DB` 操作 `db.*` 表记录并执行 `RunInTx` 跨表事务，不设 `Repository / DAL` 透传层，也不造 `1:1` 假接口）。
   - **自托管 Cookie 安全准则**：内网自托管常通过纯 HTTP（如 `http://10.x.x.x:8080`）运行生产实例，`auth` 签发 Session Cookie 的 `Secure` 属性必须按实际请求协议（`c.Scheme() == "https"`）动态判定，**严禁绑死 `Env == "prod"`**；会话被关闭（踢下线）后须同步通知断开活跃流式连接。
3. **共享数据库底座与表结构（`internal/db`）**：
   - **绝不反向依赖 `feature/*` 或 `server`**。接收单一连接串（按 `postgres://` / `postgresql://` 前缀识别 PostgreSQL，其余走 SQLite），管理连接池（PostgreSQL 限制合理 `MaxOpenConns`）、内聚的 `migrations/{sqlite,postgres}` 显式 SQL 迁移与 `WrapErr(err)` 双库错误转换，并在优雅停机排空 HTTP 请求后显式 `Close()`（保障 SQLite WAL 退出 Checkpoint 刷盘）。
   - **`table_*.go` 统一命名归类**：所有数据库表结构体统一以 `table_*.go` 命名内聚于 `internal/db`（`db.User`、`db.Session`、`db.Target`、`db.Project`、`db.Release`、`db.ReleaseStep`），彻底破除各业务切片跨表查询的循环依赖。
   - **双库硬约束**：SQLite 数据目录权限收紧为 `0o750`，强制注入池级 `_pragma`（`WAL`、`busy_timeout(5000)`、`foreign_keys(1)`、`synchronous(NORMAL)`）并设置 `SetMaxOpenConns(1)`。
4. **部署执行驱动与反向隧道底座（`internal/provider/{compose, k8s}` + `tunnel.go`）**：
   - 统一定义标准 5 步发布执行接口（`preflight -> prepare -> pull -> apply -> verify`）：`compose/` 封装 `docker compose -p <project> --remove-orphans` 生命周期，`k8s/` 封装多文档 Manifest Server-Side Apply、`lane.io/project=<project>` 统一打标与孤儿 Prune / Rollout 监测；
   - `tunnel.go` 基于纯标准库 `net/http` 封装服务端在线 Agent 长轮询调度中心（鉴权并释放 DB 连接后在内存 `select` 挂起最多 ~25s，供 `target` 接入/踢断、供 `release` 与 `project` 0ms 唤醒下发任务并接收批量日志流）与 `-agent` 客户端自动退避重连循环。
5. **基础叶子工具包（`internal/errs`、`internal/crypto`）**：
   - 零业务依赖，分别提供统一业务错误码与密码学纯函数（AES-256-GCM 机密变量加解密、Argon2id 密码哈希），直接平铺不套 `pkg/common` 父目录。
6. **前端“薄 `routes/` + 厚 `features/`”同构架构**：
   - **`web/src/routes/`（薄 URL 路由地图层）**：位于 `src/` 第一级，目录树 1:1 镜像浏览器 URL 路径；每个路由文件保持极薄（≤ 30~40 行），仅负责提取路由参数与拼装页面区块，**严禁在 `routes/` 内写复杂表单状态或业务 `fetch` 请求**。
   - **`web/src/features/{auth, target, project, release}`（厚业务特性层）**：与后端 `internal/feature/*` 1:1 同词根对齐，内聚各业务域的复杂组件、YAML/`.env` 编辑器、SSE 日志终端、API 调用与 TS 类型，各 `features/*` 之间零横向互相引用。
7. **目录单复数与根目录封顶规范**：
   - **单复数准则**：所有 Go Package 目录一律用**单数**（`cmd`、`db`、`provider`、`server`、`feature/{auth,target,project,release}`；仅避让内置 `error` 的 `errs` 例外），非 Go 包静态集合目录用**复数**（`docs/`、`migrations/`）；前端第一层分类容器用**复数**（`routes/`、`features/`、`components/`），第二层业务域名与后端一致用**单数**（`auth`、`target`、`project`、`release`）。
   - **根目录封顶白名单**：仓库根目录仅允许存在 `AGENTS.md`、`prd.md`（或归档入 `docs/`）、`cmd/`、`internal/`、`web/`、`tests/`、`docs/`、按需交付目录 `deploy/`，以及被 `.gitignore` 忽略的 `data/`、`tmp/`、`bin/`。

---

## 四、全栈目标目录结构蓝图

```text
lane/
├── AGENTS.md                       # 编码原则、数据库设计规范与分层测试铁律
├── prd.md                          # 产品需求文档（Project / Target / Release 核心规范）
├── Makefile                        # 唯一构建与开发编排入口（原地构建，零文件复制胶水）
├── Dockerfile                      # [按需] 多阶段单二进制镜像（内置静态 docker/compose CLI 支持 local-docker）
├── go.mod                          # Go 模块定义（含 ignore ./web/node_modules 与 ./tests/e2e/node_modules）
├── go.sum
├── .gitignore
│
├── docs/                           # 架构规范与决策文档（静态集合，复数）
│   ├── architecture.md             # 系统架构与技术选型规范（本文档）
│   └── decisions.md                # 技术选型横向对比与决策记录（ADR）
│
├── deploy/                         # [后期按需] 自托管交付清单（Docker Compose / K8s 部署模板）
│
├── cmd/                            # Go 二进制入口（单数，同二进制承载 Server 与 -agent 模式）
│   └── lane/
│       └── main.go                 # 唯一装配入口：解析 flag/env；-agent 启动反向 Agent，默认装配 Server
│
├── internal/                       # 后端私有实现（5 个零业务依赖底座 + 1 个 feature 切片区）
│   ├── errs/                       # [技术底座 1 - 叶子] 零外部依赖的业务语义错误码
│   │   └── error.go
│   │
│   ├── crypto/                     # [技术底座 2 - 叶子] 密码学纯函数
│   │   ├── secret.go               # AES-256-GCM 项目机密变量信封加解密
│   │   └── password.go             # Argon2id 密码哈希与恒定时间校验
│   │
│   ├── db/                         # [技术底座 3 - 存储] 连接池、双库迁移、错误转换 + table_*.go 表结构
│   │   ├── db.go                   # *sql.DB 打开、Goose 迁移执行、*bun.DB 构建
│   │   ├── errors.go               # WrapErr: 双库底层驱动错误转 errs.NotFound / Conflict
│   │   ├── migrations/             # 双库独立版本化 SQL（静态集合，复数；严禁 AutoMigrate）
│   │   │   ├── sqlite/
│   │   │   └── postgres/
│   │   ├── table_auth.go           # db.User / db.Session 表结构
│   │   ├── table_target.go         # db.Target 表结构（内置 local 与远端 Agent 部署目标）
│   │   ├── table_project.go        # db.Project 表结构（固定 target_type、关联同类型 target_id、单份 manifest_yaml 与加密机密）
│   │   └── table_release.go        # db.Release / db.ReleaseStep 表结构
│   │
│   ├── provider/                   # [技术底座 4 - 驱动与隧道] 本机执行器、反向隧道与同项目执行互斥锁
│   │   ├── provider.go             # Executor 接口（5 步 Release 执行、restart/stop/down 实例管控、项目级内存锁）
│   │   ├── tunnel.go               # HTTP 长轮询 Agent 调度中心（Server Hub）
│   │   ├── agent.go                # -agent 客户端长轮询循环、任务执行与批量事件上报
│   │   ├── compose.go              # Docker Compose 整栈驱动 (docker compose -p <project> --remove-orphans)
│   │   └── k8s.go                  # Kubernetes 整栈驱动 (多文档 SSA + lane.io/project 标签与孤儿 Prune)
│   │
│   ├── server/                     # [技术底座 5 - 引擎] 纯 HTTP 引擎与 SPA 托管外壳（零 feature/* 导入！）
│   │   ├── server.go               # Echo 实例、边界限流/超时、探针、暴露 /api/v1 路由组
│   │   └── spa.go                  # 接收外部注入的 fs.FS 实现 GET/HEAD 静态缓存分级与 SPA HTML5 回退
│   │
│   └── feature/                    # [垂直业务切片区 - Go 单数规范] 各切片平行正交（handler.go + service.go）
│       ├── auth/                   # 单人认证与在线会话切片
│       │   ├── service.go          # 首启 Setup、密码校验、在线会话查询与即时踢下线、改密全踢
│       │   ├── handler.go          # Echo 路由注册与本包私有 DTO
│       │   └── middleware.go       # Echo Session Cookie 认证中间件
│       ├── target/                 # 部署目标与 Agent 接入切片
│       │   ├── service.go          # 启动自动注册 local-docker/local-k8s、Agent Token 签发/重置与踢断连接
│       │   └── handler.go          # REST 路由 + /api/v1/agent/{poll,events} 长轮询心跳与事件回传入口
│       ├── project/                # 项目编排、目标切换与实例启停管控切片
│       │   ├── service.go          # 项目 CRUD、同类型目标/NS 切换、YAML 与机密加密存储、restart/stop/down 管控
│       │   └── handler.go          # Echo 路由注册与本包私有 DTO
│       └── release/                # 版本发布 5 步异步执行切片
│           ├── service.go          # 快照冻结、5 步发布编排（涵盖首次上线/启动/更新）与 provider 调度
│           ├── logstream.go        # 分步实时日志内存广播器（脱敏 + 支持被踢会话即时断流）
│           └── handler.go          # REST 路由 + SSE 分步实时日志流
│
├── web/                            # 前端工程根目录（由 pnpm 管理，附带原地零拷贝嵌入桥接声明）
│   ├── embed_prod.go               # //go:build embed  —— //go:embed all:dist
│   ├── embed_dev.go                # //go:build !embed —— 返回 nil
│   ├── package.json
│   ├── components.json             # shadcn 配置 (style: "base-nova")
│   ├── vite.config.ts              # Vite 8 + React + Tailwind v4 + /api 代理
│   └── src/
│       ├── main.tsx
│       ├── index.css
│       ├── router.tsx              # React Router 集中路由表（绑定 routes/ 视图）
│       ├── routes/                 # [薄 URL 路由地图层 - 复数容器] 1:1 镜像 URL 层级
│       │   ├── _layout.tsx         # 控制台唯一全局框架外壳（导航栏 + Outlet）
│       │   ├── index.tsx           # 首页（导向 /projects）
│       │   ├── setup.tsx           # 首启初始化页 (/setup)
│       │   ├── login.tsx           # 登录页 (/login)
│       │   ├── projects/           # 项目列表与项目编排/发布主页 (/projects, /projects/:name)
│       │   ├── releases/           # 发布单 5 步进度与实时日志详情页 (/releases/:id)
│       │   ├── targets.tsx         # 部署目标与 Agent 接入页 (/targets)
│       │   └── settings.tsx        # 在线会话管理（即时踢人）与改密页 (/settings)
│       ├── features/               # [厚业务特性层 - React 复数规范] 与后端 internal/feature/* 1:1 对齐
│       │   ├── auth/               # Setup/登录表单、在线会话列表与踢人交互、auth API 与类型
│       │   ├── target/             # 目标卡片、一键复制 Agent 安装命令弹窗、target API 与类型
│       │   ├── project/            # 目标切换器、YAML & .env 机密编辑器、单服务模板填充、project API 与类型
│       │   └── release/            # 分步进度时间线、SSE 实时日志终端、历史 YAML 载入、release API 与类型
│       ├── components/             # [跨业务纯 UI 层 - 复数容器]
│       │   └── ui/                 # 100% 无业务的 shadcn (Base UI) 原子组件
│       ├── hooks/                  # [按需生成] 全局通用 UI Hooks（对齐 shadcn CLI 默认 "@/hooks" 路径）
│       └── lib/                    # 纯技术工具底座（统一 fetch 客户端、cn() 工具，零业务代码）
│
├── tests/                          # 统一集成测试与全栈端到端测试目录（不在 internal/ 或 web/ 散落业务测试）
│   ├── integration/                # 后端真实 HTTP -> feature -> SQLite/PG 端到端集成测试
│   └── e2e/                        # [随首个用户工作流落地] Playwright + 编译后单二进制全栈 E2E 测试
│
├── data/                           # [git ignored] 本地运行时的 SQLite 数据库与持久化文件落点
├── tmp/                            # [git ignored] 开发期临时编译文件
└── bin/                            # [git ignored] 单二进制编译产物输出目录
```
