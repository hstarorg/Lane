# Lane 系统架构与技术选型规范

> **项目定位**：Lane —— 开源应用部署与发布管理平台（涵盖 Docker / Kubernetes / AWS 等全局顶层部署环境，以及产品、应用与发布编排管理）。
> **交付形态**：前后端同仓（Monorepo-lite）、**单二进制一体化部署（Single-Binary，`CGO_ENABLED=0`）**，统一通过根级 `Makefile` 编排构建。
> **选型背景备查**：各项技术的横向对比与取舍依据归档于 [decisions.md](./decisions.md)。

---

## 一、技术栈定案

### 1.1 后端技术栈

| 领域 | 选定技术 / 模块 | 说明 |
| :--- | :--- | :--- |
| **语言与编译** | Go `1.27+` (`github.com/hstarorg/lane`) | `CGO_ENABLED=0` 静态编译；根 `go.mod` 使用 `ignore ./web/node_modules` 屏蔽前端依赖树扫描 |
| **HTTP 框架** | `github.com/labstack/echo/v5` | 标准 `net/http` 底座；统一 `func(c *echo.Context) error` 错误返回与 `StartConfig` 优雅停机 |
| **配置与日志** | Go 标准库 (`flag` + `os.Getenv` + `log/slog`) | 单一 `-db` 连接串自动识别双库；构建元信息优先复用 `runtime/debug.ReadBuildInfo`；开发态 `TextHandler`、生产态 `JSONHandler` |
| **参数校验** | `github.com/go-playground/validator/v10` | 挂载至 Echo `Validator`，提取 `json` tag 作为报错字段名 |
| **数据库驱动** | `modernc.org/sqlite` + `github.com/jackc/pgx/v5` | 默认支持**纯 Go 免 CGO SQLite（单文件开箱即用）**与**PostgreSQL（`postgres://` URL 生产集群）**双库 |
| **数据查询客户端** | `github.com/uptrace/bun` (`sqlitedialect` / `pgdialect`) | 基于标准 `*sql.DB`，SQL-First 零隐式魔法；业务 `Service` 直持 `*bun.DB` 查询，不设冗余 Repository/DAL 层 |
| **Schema 迁移** | `github.com/pressly/goose/v3` (`NewProvider` API) | **严禁 `AutoMigrate`**；在 `internal/db/migrations/{sqlite,postgres}` 独立维护两套显式 SQL |
| **认证与权限** | 标准库自建结构化 `sessions` 表 + 原生 Go RBAC | `crypto/rand.Text()` + `SHA-256` 落库；Web 走同源 `HttpOnly; SameSite=Lax` Cookie（`Secure` 按请求实际 HTTPS 协议动态判定），CI 走 `Bearer lane_pat_*` |
| **密码学** | `golang.org/x/crypto` + 标准库 `crypto/cipher` | Argon2id 密码哈希（恒定时间比对）；AES-256-GCM 加密全局环境敏感凭据 |
| **实时流传输** | 标准库 HTTP SSE + `github.com/coder/websocket` | 部署实时日志流采用 SSE（`http.ResponseController.Flush()`）；容器交互终端采用 WebSocket |

### 1.2 前端与构建工具链

| 领域 | 选定技术 / 模块 | 说明 |
| :--- | :--- | :--- |
| **包管理与构建** | `pnpm` (`12.x`) + `Vite 8` (Rolldown) | 前端工程位于 `web/`，生产产物输出至标准 `web/dist` 并由 `web/embed_prod.go` 原地零拷贝嵌入 |
| **UI 与语言** | `React 19` + `TypeScript 5.x` | 函数式组件与严格类型检查 |
| **前端路由** | `react-router` (`v7`, Data Mode) | 使用 `createBrowserRouter` + `<RouterProvider>`，输出 100% 纯静态 SPA |
| **样式与组件** | `Tailwind CSS v4` (`@tailwindcss/vite`) + `shadcn/ui` (**Base UI**) | 零 Tailwind 配置文件；基于 `@base-ui/react`（`-b base`）与 `lucide-react` 图标，组件按需添加 |
| **统一编排** | GNU Make（兼容 macOS 自带 `GNU Make 3.81`） | 根级 `Makefile` 统一管理依赖、开发联调、测试、静态检查与跨平台单二进制打包 |

---

## 二、前后端一体化运行架构

```mermaid
flowchart LR
    subgraph PROD["生产态：单二进制部署 (bin/lane)"]
        BrowserP["浏览器 / CI 客户端"] -->|"/api/v1/* (REST / SSE / WS)\n/healthz, /readyz\n/* (前端页面与静态资源)"| EchoProd["Go Echo v5 (:8080)"]
        EchoProd -->|"/api/v1/*"| FeatLayer["internal/feature/* (handler -> service) -> db / provider"]
        EchoProd -->|"非 /api 路径"| EmbeddedUI["embed.FS (web/dist 原地嵌入)\n静态文件 immutable + SPA no-cache 回退"]
    end

    subgraph DEV["开发态：热重载联调 (make dev)"]
        BrowserD["浏览器 (:5173)"] -->|"HMR 热更新"| ViteDev["Vite 8 Dev Server (:5173)"]
        ViteDev -->|"同源 Proxy: /api/* (ws: true)"| EchoDev["Go Echo v5 (:8080)\n(!embed 模式秒级编译)"]
    end
```

### 关键运行边界规则
1. **原地零拷贝嵌入解耦**：通过 `web/embed_prod.go`（`//go:build embed`，`//go:embed all:dist`）与 `web/embed_dev.go`（`//go:build !embed`，返回 `nil`）分离编译，由 `cmd/lane` 将 `fs.FS` 注入 `internal/server`。日常开发与 `go test ./...` 无需生成 `web/dist` 即可直接通过；生产构建零文件复制、不污染 `internal/` 源码目录。
2. **路由与缓存分级铁律（同时覆盖 `GET` 与 `HEAD`）**：
   - `/api/*`、`/healthz`、`/readyz` 未命中路由时直接返回标准 **JSON 404**，绝不回退为 `index.html`；
   - `/assets/*` 带内容哈希的静态文件命中时返回 `Cache-Control: public, max-age=31536000, immutable`；**未命中时直接返回 404**（禁止回退 `index.html`，防止发版后旧 chunk 被永久错误缓存）；
   - `/`、`/index.html` 与其余前端路由统一通过 `c.FileFS` 返回 `index.html` 并设置 `Cache-Control: no-cache`（避免 `http.FileServerFS` 对 `/index.html` 触发 `301` 重定向）。

---

## 三、全栈模块化架构与目录结构规范

### 3.1 后端依赖拓扑（`cmd/lane` 顶层装配 + 平行正交 `feature/` + 零业务依赖底座）

`internal/` 第一级严格固定为 **5 个零业务依赖的技术底座包（`errs`、`crypto`、`db`、`provider`、`server`）** 与 **1 个统一承载垂直业务切片的 `feature/` 分区**：
- **彻底单向底座**：路由注册由最顶层 `cmd/lane` 完成（实例化各 `feature/*` 并挂载至 `server` 暴露的路由组），**`internal/server` 及所有技术底座包均不导入任何 `internal/feature/*`**；
- **业务切片正交**：`feature/*` 下各业务切片彼此平行独立、互不横向耦合（除基础身份认证 `auth` 外，共享数据与能力一律下沉通过 `db`、`crypto`、`provider` 底座交互）。

```mermaid
flowchart TD
    CMD["cmd/lane\n(唯一装配入口: 解析配置、组装底座、将各 feature/* 注册至 server)"]

    CMD --> FEAT_RELEASE["internal/feature/release\n(handler.go + service.go + runner.go + logstream.go)"]
    CMD --> FEAT_APP["internal/feature/app\n(handler.go + service.go)"]
    CMD --> FEAT_ENV["internal/feature/env\n(handler.go + service.go)"]
    CMD --> FEAT_AUTH["internal/feature/auth\n(handler.go + service.go + middleware.go)"]
    CMD --> SERVER["internal/server\n(纯 HTTP 引擎底座: Echo / 全局错误 / 探针 / SPA，零 feature 导入)"]
    CMD --> WEB["web\n(DistFS 静态资源原地嵌入桥接)"]

    FEAT_RELEASE --> FEAT_AUTH
    FEAT_APP --> FEAT_AUTH
    FEAT_ENV --> FEAT_AUTH

    FEAT_RELEASE --> PROVIDER["internal/provider\n(外部基础设施驱动底座: Docker / K8s / AWS)"]
    FEAT_ENV --> PROVIDER

    FEAT_RELEASE --> DB["internal/db\n(数据库底座: *bun.DB / 双库迁移 / 错误转换 / table_*.go 表结构)"]
    FEAT_APP --> DB
    FEAT_ENV --> DB
    FEAT_AUTH --> DB
    SERVER --> DB

    FEAT_RELEASE --> CRYPTO["internal/crypto\n(叶子包: AES-256-GCM / Argon2id)"]
    FEAT_ENV --> CRYPTO
    FEAT_APP --> CRYPTO
    FEAT_AUTH --> CRYPTO

    SERVER -.-> ERRS["internal/errs\n(叶子包: 统一业务语义错误码)"]
    FEAT_RELEASE -.-> ERRS
    FEAT_APP -.-> ERRS
    FEAT_ENV -.-> ERRS
    FEAT_AUTH -.-> ERRS
    DB -.-> ERRS
```

### 3.2 各部分职责与核心工程铁律

1. **纯净 HTTP 引擎外壳（`internal/server`）**：
   - **零业务反向依赖，永远保持精简（仅 `server.go` + `spa.go` 两个实现文件）**。负责创建 Echo v5 实例、注册全局中间件（含 `BodyLimit` 请求体限流）与 `validator/v10`、全局 `HTTPErrorHandler`、系统探针（`/healthz`、`/readyz`、`/api/v1/info`）、`ReadHeaderTimeout` 慢连接防护（**不设短全局 `WriteTimeout`**，以免掐断长连接 SSE 日志流与 WebSocket），以及接收 `uiFS fs.FS` 托管 SPA。
   - **默认安全（Secure-by-Default）装配**：`server` 仅暴露基础 `/api/v1` 路由组 `API()`（不在未挂鉴权时预置空壳 `ProtectedAPI()`）；由顶层 `cmd/lane/main.go` 挂载 `auth` 鉴权中间件派生出受保护路由组并注册各业务切片，新增业务特性无需修改 `internal/server`。
2. **垂直业务切片区（`internal/feature/{auth, env, app, release, ...}`）**：
   - **切片间正交独立**：禁止业务切片之间横向互相依赖（若后续“产品空间与成员权限 `product`”与“具体应用服务 `app`”职责变重，直接平级拆分为 `feature/product` 与 `feature/app`，不在单个切片内再叠套子文件夹）。
   - **切片内高内聚**：同包下拆分 `handler.go`（Echo 路由注册、本包私有 DTO，命名零冲突）与 `service.go`（**严禁导入 `echo` 或接收 `*echo.Context`**，直持 `*bun.DB` 操作 `db.*` 表记录并执行 `RunInTx` 跨表事务，不设 `Repository / DAL` 透传层，也不造 `1:1` 假接口）。
   - **自托管 Cookie 安全准则**：内网自托管常通过纯 HTTP（如 `http://10.x.x.x:8080`）运行生产实例，`auth` 签发 Session Cookie 的 `Secure` 属性必须按实际请求协议（`c.Scheme() == "https"`）动态判定，**严禁绑死 `Env == "prod"`**。
3. **共享数据库底座与表结构（`internal/db`）**：
   - **绝不反向依赖 `feature/*` 或 `server`**。接收单一连接串（按 `postgres://` / `postgresql://` 前缀识别 PostgreSQL，其余走 SQLite），管理连接池、内聚的 `migrations/{sqlite,postgres}` 显式 SQL 迁移与 `WrapErr(err)` 双库错误转换，并在进程优雅停机排空 HTTP 请求后显式 `Close()`（保障 SQLite WAL 退出 Checkpoint 刷盘）。
   - **`table_*.go` 统一命名归类**：所有数据库表结构体统一以 `table_*.go` 命名内聚于 `internal/db`（`db.User`、`db.Environment`、`db.App`、`db.Release`），与引擎文件 `db.go` / `errors.go` 清晰区分，同时彻底破除各业务切片跨表查询的循环依赖。
   - **双库硬约束**：SQLite 数据目录权限收紧为 `0o750`，强制注入池级 `_pragma`（`WAL`、`busy_timeout(5000)`、`foreign_keys(1)`、`synchronous(NORMAL)`）并设置 `SetMaxOpenConns(1)`；动态切片与异构配置统一按 JSON 存取。
4. **外部基础设施驱动底座（`internal/provider/{docker, k8s, aws}`）**：
   - 多实现变化的真实接缝（Real Seam），定义精简的 `Driver` 接口封装底层容器与云原生 SDK。
5. **基础叶子工具包（`internal/errs`、`internal/crypto`）**：
   - 零业务依赖，分别提供统一业务错误码与密码学纯函数（AES-256-GCM、Argon2id），直接平铺不套 `pkg/common` 父目录。
6. **前端“薄 `routes/` + 厚 `features/`”同构架构**：
   - **`web/src/routes/`（薄 URL 路由地图层）**：位于 `src/` 第一级，目录树 1:1 镜像浏览器 URL 路径（打开 `src/` 一眼看清全站页面与层级）；每个路由文件保持极薄（≤ 30~40 行），仅负责提取路由参数与拼装页面区块（含跨模块组合页如概览 Dashboard），**严禁在 `routes/` 内写复杂表单状态或 `fetch` 请求**。
   - **`web/src/features/{auth, env, app, release}`（厚业务特性层）**：符合 React 社区主流命名规范，与后端 `internal/feature/*` 1:1 同词根对齐，内聚各业务域的复杂组件、弹窗表单、Hooks、API 调用与 TS 类型，前端各 `features/*` 之间同样保持零横向互相引用。
7. **目录单复数与根目录封顶规范**：
   - **单复数准则**：遵循各语言官方母语规范——所有 Go Package 目录一律用**单数**（`cmd`、`db`、`provider`、`server`、`feature/{auth,env,app,release}`；仅避让内置 `error` 类型的 `errs` 例外），非 Go 包的静态文件集合目录用**复数**（`docs/`、`migrations/`）；前端第一层分类容器沿用 React 生态标准用**复数**（`routes/`、`features/`、`components/`），第二层具体业务域名与后端一致用**单数**（`auth`、`env`、`app`、`release`）。
   - **根目录封顶白名单**：仓库根目录仅允许存在 `cmd/`、`internal/`、`web/`、`docs/`、按需交付目录 `deploy/`，以及被 `.gitignore` 忽略的 `data/`、`tmp/`、`bin/`。

---

### 3.3 全栈目标目录结构蓝图

```text
lane/
├── Makefile                        # 唯一构建与开发编排入口（原地构建，零文件复制胶水）
├── Dockerfile                      # [后期按需] 多阶段单二进制构建镜像
├── go.mod                          # Go 模块定义（含 `ignore ./web/node_modules`）
├── go.sum
├── .gitignore                      # 忽略 bin/、tmp/、data/、web/node_modules/、web/dist/
│
├── docs/                           # 架构规范与决策文档（静态集合，复数）
│   ├── architecture.md             # 系统架构与技术选型规范（本文档）
│   └── decisions.md                # 技术选型横向对比与决策记录（ADR）
│
├── deploy/                         # [后期按需] 自托管部署交付清单（Docker Compose / K8s / Helm）
│
├── cmd/                            # Go 二进制入口（单数）
│   └── lane/
│       └── main.go                 # 唯一装配入口：标准库 flag/env 解析、初始化底座、挂载各 feature/*、优雅停机并关闭 db
│
├── internal/                       # 后端私有实现（顶层严格固定为：5 个零业务依赖底座 + 1 个 feature 切片区）
│   ├── errs/                       # [技术底座 1 - 叶子] 零外部依赖的业务语义错误码（避让内置 error）
│   │   └── error.go
│   │
│   ├── crypto/                     # [技术底座 2 - 叶子] 密码学纯函数
│   │   ├── secret.go               # AES-256-GCM 敏感凭据信封加解密
│   │   └── password.go             # Argon2id 密码哈希与恒定时间校验
│   │
│   ├── db/                         # [技术底座 3 - 存储] 连接池、双库迁移、错误转换 + table_*.go 表结构
│   │   ├── db.go                   # *sql.DB 打开、Goose 迁移执行、*bun.DB 构建
│   │   ├── errors.go               # WrapErr: 双库底层驱动错误转 errs.NotFound / Conflict
│   │   ├── migrations/             # 双库独立版本化 SQL（静态集合，复数；严禁 AutoMigrate）
│   │   │   ├── sqlite/
│   │   │   └── postgres/
│   │   ├── table_auth.go           # db.User / db.Session / db.APIToken 表结构
│   │   ├── table_env.go            # db.Environment / db.EnvironmentProduct 表结构
│   │   ├── table_app.go            # db.Product / db.ProductMember / db.App 表结构
│   │   └── table_release.go        # db.Release / db.Task / db.AuditLog 表结构
│   │
│   ├── provider/                   # [技术底座 4 - 驱动] 多部署目标真实接缝
│   │   ├── provider.go             # Driver 统一接口 (Ping / Deploy / Rollback / Inspect / Exec)
│   │   ├── docker/                 # Docker 驱动实现
│   │   ├── k8s/                    # Kubernetes 驱动实现
│   │   └── aws/                    # AWS 驱动实现
│   │
│   ├── server/                     # [技术底座 5 - 引擎] 纯 HTTP 引擎与 SPA 托管外壳（零 feature/* 导入！）
│   │   ├── server.go               # Echo 实例、边界限流/超时、全局错误映射、Validator、系统探针、暴露 /api/v1 路由组
│   │   └── spa.go                  # 接收外部注入的 fs.FS 实现 GET/HEAD 静态缓存分级与 SPA HTML5 回退
│   │
│   └── feature/                    # [垂直业务切片区 - Go 单数规范] 各切片平行正交（包内 handler.go + service.go）
│       ├── auth/                   # 认证与鉴权切片
│       │   ├── service.go          # 纯 Go 业务逻辑（密码校验、Session 签发/踢下线、RBAC）
│       │   ├── handler.go          # Echo 路由注册与本包私有 DTO
│       │   └── middleware.go       # Echo Session Cookie / Bearer PAT 认证与鉴权中间件
│       ├── env/                    # 全局部署环境切片 (Docker / K8s / AWS)
│       │   ├── service.go          # 纯 Go 业务逻辑（凭据加解密、连通性探活、查 db.Release 删除保护）
│       │   └── handler.go          # Echo 路由注册与本包私有 DTO
│       ├── app/                    # 产品与应用切片（重度演进后可平级拆分为 product/ 与 app/）
│       │   ├── service.go          # 纯 Go 业务逻辑（成员角色、配置组装、敏感变量加密、环境准入绑定）
│       │   └── handler.go          # Echo 路由注册与本包私有 DTO
│       └── release/                # 发布编排与异步执行切片
│           ├── service.go          # 发布状态机、环境保护门槛校验、回滚编排
│           ├── runner.go           # 后台持久化任务 Worker Pool 与取消控制
│           ├── logstream.go        # 部署实时日志内存 RingBuffer 与多端广播
│           └── handler.go          # REST 路由 + SSE 实时日志流 + WebSocket 容器终端
│
├── web/                            # 前端工程根目录（由 pnpm 管理，附带原地零拷贝嵌入桥接声明）
│   ├── embed_prod.go               # //go:build embed  —— //go:embed all:dist
│   ├── embed_dev.go                # //go:build !embed —— 返回 nil（免除开发与单测对 dist 的依赖）
│   ├── package.json
│   ├── components.json             # shadcn 配置 (base: "base")
│   ├── vite.config.ts              # Vite 8 + React + Tailwind v4 + /api 代理
│   └── src/
│       ├── main.tsx
│       ├── index.css
│       ├── router.tsx              # React Router v7 集中路由表（绑定 routes/ 视图）
│       ├── routes/                 # [薄 URL 路由地图层 - 复数容器] 1:1 镜像 URL 层级，仅做参数提取与区块拼装
│       │   ├── _layout.tsx         # 控制台唯一全局框架外壳（导航栏 + 当前用户菜单 + Outlet）
│       │   ├── index.tsx           # 概览页 (/)
│       │   ├── login.tsx           # 登录页 (/login)
│       │   ├── environments/       # 全局部署环境路由 (/environments, /environments/:id)
│       │   ├── apps/               # 应用路由 (/apps, /apps/:id)
│       │   └── releases/           # 发布单路由 (/releases/:id)
│       ├── features/               # [厚业务特性层 - React 主流复数规范] 与后端 internal/feature/* 1:1 对齐
│       │   ├── auth/               # 登录表单、权限守卫、auth API 请求与 TS 类型
│       │   ├── env/                # 环境表格、Docker/K8s/AWS 专属配置弹窗、env API 与类型
│       │   ├── app/                # 应用列表、环境变量编辑器、app API 与类型
│       │   └── release/            # 发布时间线、SSE 实时日志组件、Web 终端组件、release API 与类型
│       ├── components/             # [跨业务纯 UI 层 - 复数容器]
│       │   └── ui/                 # 100% 无业务的 shadcn (Base UI) 原子组件
│       ├── hooks/                  # [按需生成] 全局通用 UI Hooks（对齐 shadcn CLI 默认 "@/hooks" 路径）
│       └── lib/                    # 纯技术工具底座（统一 fetch 客户端、cn() 工具，零业务代码）
│
├── data/                           # [git ignored] 本地运行时的 SQLite 数据库与持久化文件落点
├── tmp/                            # [git ignored] 开发期临时编译文件
└── bin/                            # [git ignored] 单二进制编译产物输出目录
```
