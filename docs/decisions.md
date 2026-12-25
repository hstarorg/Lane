# Lane 技术选型对比与架构决策记录（ADR）

本文档归档 Lane 项目在架构设计阶段的关键技术对比、权衡过程与裁剪依据，供后续维护与演进备查。当前生效的架构规范请直接参阅 [architecture.md](./architecture.md)。

---

## ADR-01：后端基础 Web 框架 —— 选择 Echo v5

Go 社区主流 Web 框架本质均为“HTTP 路由 + 中间件微框架”。针对**单二进制一体化部署、标准云原生 SDK 对接（Docker / K8s / AWS）以及 SSE 日志流 / WebSocket 终端**场景对比如下：

| 候选方案 | 底层引擎 | 优势 | 针对 Lane 场景的短板 / 风险 | 结论 |
| :--- | :--- | :--- | :--- | :--- |
| **Echo v5** | 标准库 `net/http` | Handler 统一返回 `error`（天然契合全局集中式错误映射）；原生拥抱 `io/fs`、`log/slog` 与 `StartConfig` 优雅停机；常用中间件完备 | v5 将 `Context` 改为结构体指针 `*echo.Context`，查阅旧版 v4 资料时需注意签名差异 | **采用** |
| **Gin v1.12** | 标准库 `net/http` | 社区体量最大；内置 `validator` | Handler 无 `error` 返回值（漏写 `return` 易引发逻辑穿透 Bug）；嵌入式 `fs.FS` 与 SPA 回退不如 Echo v5 顺滑 | 不采用 |
| **Chi v5 / 标准库 `ServeMux`** | 标准库 `net/http` | 100% 原生 `http.Handler` 签名，极简克制 | 无内置 JSON 绑定、集中错误返回与常用周边中间件，需在项目内先自行二次封装一层微框架样板 | 不采用 |
| **Fiber v3** | `fasthttp` | 类 Express API，纯基准吞吐跑分高 | **非标准 `net/http` 底座**：对接 K8s API 代理、标准 SSE `http.ResponseController`、`promhttp`、WebSocket 及云原生生态存在长期适配割裂 | 排除 |
| **GoFrame / Beego / Kratos** | 自研体系 / gRPC | 全家桶组件或微服务治理齐全 | Kratos 偏微服务 gRPC（对单二进制自托管过重）；GoFrame/Beego 自造大量非标轮子，对开源协作不够友好 | 排除 |

---

## ADR-02：API 契约与参数校验 —— 选择原生 Echo v5 + `validator/v10`

围绕“参数绑定校验、OpenAPI 文档生成、前后端类型对齐”对四条技术路线评估如下：

| 路线 | 技术组合 | 核心优势 | 真实代价与痛点 | 结论 |
| :--- | :--- | :--- | :--- | :--- |
| **原生代码派** | **原生 Echo v5** + **`go-playground/validator/v10`** | 全项目（普通 CRUD、读写 Session Cookie、Multipart 上传、SSE 日志流、WebSocket 终端）保持**唯一一套 `*echo.Context` 写法与统一 `errs` 错误处理**；`validator/v10` 内置 `hostname_port`、`cidr`、`semver` 及 `required_if` 跨字段联动校验，极贴合基础设施配置校验 | 代码不自动生成 OpenAPI JSON；同仓开发初期由前端直接维护 TS 类型，待对外开放 API 稳定后再按需通过 `swag v2 --v3.1` 生成文档 | **采用** |
| **结构体契约派** | Echo v5 + **`Huma v2`** (`humaecho`) | 代码即 OpenAPI 3.1（永不脱节），前端可用 `openapi-typescript` 自动生成类型 | **实质架空 Echo**（Handler 内无 `*echo.Context`），种 Cookie 需绕道返回结构体响应头映射；WebSocket/复杂流式仍需退回原生 Echo，造成**两套 Handler 签名与错误处理并存**；跨字段条件校验不如 `validator/v10` 顺手 | 不采用 |
| **YAML 先行派** | **`oapi-codegen`** (`echo5-server`) | 前后端契约严谨，服务端保持原生 Echo v5 体系 | 早期领域模型高频演进阶段链路过重（每次增改字段均需先改大段 YAML 再重新生成代码） | 不采用 |
| **RPC 全栈派** | **`ConnectRPC`** + Protobuf (`buf`) | 全栈强类型 + 原生支持 Server Streaming | 非 RESTful URL 风格，对外部 `curl` / CI Webhook 脚本调用不够直观，且需引入 `buf` 编译链 | 不采用 |

---

## ADR-03：数据访问层与双库迁移 —— 选择 `uptrace/bun` + `pressly/goose/v3`（禁用 `AutoMigrate`）

**前置约束**：
1. 默认同时支持 **嵌入式 SQLite（单二进制零外部依赖启动，需 `CGO_ENABLED=0`）** 与 **PostgreSQL（生产高并发部署）** 双库；
2. **严禁使用黑盒 `AutoMigrate`**，双库建表与演进脚本必须各自独立、显式可审计；
3. 需顺畅支持控制台高频的“动态多条件组合筛选 + 分页”。

| 流派 | 代表库 | 核心优势 | 在上述三大约束下的权衡 | 结论 |
| :--- | :--- | :--- | :--- | :--- |
| **SQL-First 轻量 ORM** | **`uptrace/bun`** + **`goose/v3`** | 直接建于标准库 `*sql.DB` 之上（与 `goose` 共享连接池），无隐式 Hook 与零值忽略陷阱，链式调用与最终 SQL 几乎 1:1 对应；启动时按驱动注入 `sqlitedialect`（配纯 Go `modernc.org/sqlite`）或 `pgdialect`（配 `jackc/pgx/v5/stdlib`），一套 Go 查询代码通吃双库 | 由 `internal/db/migrations/{sqlite,postgres}` 独立维护显式 SQL；Model 层动态数组与异构扩展配置统一按 JSON 存取（不使用 PG 专属 `bun:",array"`） | **采用** |
| **传统全功能 ORM** | **`GORM`** (`gorm.io/gorm`) | 社区体量大，内置跨方言 `AutoMigrate` 与 `datatypes` | 一旦明确禁用 `AutoMigrate`、坚持双库独立 SQL 迁移，GORM 最大的跨方言自动建表优势归零，反而留下厚重的 Callback 调用链与新老双轨 API（传统链式 vs v1.30+ 泛型 `gorm.G`）历史包袱 | 不采用 |
| **标准库薄封装** | **`sqlx`** + **`squirrel`** | 极致轻量透明，SQL 100% 手写 | 所有表 CRUD 样板代码繁琐，且双库手写查询 SQL 需处处人工对齐占位符与方言函数差异 | 不采用 |
| **纯 SQL 代码生成** | **`sqlc`** | 零反射、编译期校验 SQL | 单一生成配置仅绑定单一数据库方言（双库需维护并桥接两套生成包），且后台动态可选多条件筛选编写别扭 | 不采用 |
| **类型安全 SQL 构建器** | **`Bob`** / **`Go-Jet`** | 基于库表生成强类型 SQL DSL | 不同方言生成各自独立的包路径（`psql.Select` vs `sqlite.Select`），运行时动态切库繁琐 | 不采用 |
| **图模型代码生成 ORM** | **`Ent`** (`entgo.io/ent`) | 100% 编译期强类型链式查询 | 代码生成量巨大（十余张表即生成数万行代码），编译变重，且深度绑定自身的 Atlas 自动迁移体系 | 不采用 |

---

## ADR-04：认证与会话管控 —— 选择单人系统 + 标准库结构化 `sessions` 表（在线可视与即时踢人）

### 1. 会话与认证方案对比
在**前后端同源单二进制 + 自带 SQLite/PostgreSQL 数据库 + 含 SSE / HTTP 长轮询流式连接**架构下：

| 候选方案 | 核心机制 | 权衡评估 | 结论 |
| :--- | :--- | :--- | :--- |
| **标准库自建标准 `sessions` 表** | `crypto/rand.Text()` 生成高熵 Token + 标准 6 列关系+KV 结构（`id`、可空 `user_id`、`token_hash`、`data JSONB`、`expires_at`、`created_at`）+ Echo 原生 `HttpOnly; SameSite=Lax` Cookie（`Secure` 按请求实际 HTTPS 协议动态判定）；登录/登出/踢人时的 IP、UA 等审计信息统一记入 `slog` 日志 | **1. 流式天然兼容**：浏览器原生 `EventSource`（SSE）不支持自定义 `Authorization` 请求头，同源 `HttpOnly` Cookie 自动安全携带；<br>**2. 兼顾按人统计踢人与动态扩展袋**：`user_id` 部分索引支撑按人头统计活跃会话与一键踢下线（直接 `DELETE`），可空 `user_id` + `data JSONB` 兼容登录前匿名受信状态暂存与会话上下文自由扩展；<br>**3. 零流式干扰**：鉴权中间件仅只读校验，无响应缓冲包装，对 SSE `Flusher` 零干扰；<br>**4. 100% 复用项目 `*bun.DB` 双库**，代码不足百行 | **采用** |
| **`alexedwards/scs/v2`** | 通用键值袋服务端 Session（`token`、`data [gob 二进制 BLOB]`、`expiry`） | 为传统 SSR 页面随时读写会话袋设计：会话设备元信息序列化藏在二进制 `BLOB` 中，无法直接用于在线会话列表查询与精确踢人；官方 Store 与项目 `Bun` 割裂；`LoadAndSave` 包装 `ResponseWriter` 在流式路由上需额外绕行 | 不采用 |
| **`echo-contrib/v5/session`** | 基于 `gorilla/sessions` | 默认偏客户端加密 Cookie 存储（服务端不落库），无法查看在线设备与主动强制踢下线 | 不采用 |
| **`echo-jwt/v5` + `golang-jwt/v5`** | 无状态 JWT | 自带 DB 无免查库收益，却无法做在线会话列表与即时踢人（补有状态会话表则退回方案一） | 不采用 |

### 2. 权限模型收敛（按单人产品定位直接砍掉 RBAC）
PRD 明确系统面向**个人开发者 / 独立运维者单人使用**（唯一主人账号由首次启动 `/setup` 初始化）：不仅不引入 Casbin / OPA 等第三方权限引擎，连多用户管理与角色（RBAC）分支也一并砍除，实现零冗余复杂度。

---

## ADR-05：前端路由、组件底座与目录标准选型

1. **React Router v7 模式选择 —— 采用 Data Mode（`createBrowserRouter` + `react-router` 单包）**：
   - *对比 Declarative Mode（`<BrowserRouter>`）*：Data Mode 提供更清晰的路由表组织、嵌套布局与路由级错误边界，更适合中大型控制台；
   - *对比 Framework Mode（`@react-router/dev/vite`, `ssr: false`）*：Framework Mode 接管 Vite 入口为 `app/root.tsx`、引入 SSR 框架编译层；而本项目由 Go 单二进制托管纯静态 SPA，永远不需要 Node SSR，Data Mode 保持 100% 标准 Vite 构建产物（`web/dist/index.html`），心智负担最低。
2. **shadcn/ui 原语底座 —— 采用 Base UI（`@base-ui/react`，`-b base -p nova` -> `style: "base-nova"`）**：
   - 2026 年起 Base UI 已成为 `shadcn` 主推底座（注：在已有 Vite 目录上执行 `shadcn init` 时需显式指定 `-b base -p nova` 以写入 `base-nova` 样式，避免回退至旧版 Radix `new-york`）。需注意多态组合使用 `render` 属性替代旧版 Radix 的 `asChild`；纯路由 `<Link>` 渲染为按钮样式时使用 `buttonVariants()` 而非 `<Button render={<Link />}>`，避免强制注入 `role="button"` 破坏无障碍语义。
3. **前端 `web/src/` 目录架构 —— 对比四大主流标准，采用“扁平化 `routes + features`（标准 4）”**：

| 主流标准流派 | 顶层 `src/` 目录形态 | 核心优势 | 真实痛点 / 代价 | 与 `shadcn` 兼容性 | 结论 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **1. Bulletproof React** | `app/` (`provider`, `router`, `routes/`) + `features/` + `components/` + `hooks/` + `lib/` | 社区认知度最高，全局启动与路由收拢在 `app/` | `routes/` 藏在二级目录 `src/app/routes/` 下，不如顶层直接查看全站路由直观 | 100% 原生匹配 | 不采用 `app/` 包装层 |
| **2. Feature-Sliced Design (FSD)** | `app/` + `pages/` + `widgets/` + `features/` + `entities/` + `shared/` | 强单向依赖规范与专用 Linter，`pages/` 在顶层可见 | **分层过重（6 层）**，日常开发极易陷入 `entity / feature / widget` 归属分类内耗，违背 KISS | 冲突（需魔改默认路径至 `shared/*`） | 排除 |
| **3. Route-Colocated（路由就近共置）** | `routes/`（各路由子目录内放 `_components/`、`_api.ts`）+ `components/ui/` + `hooks/` + `lib/` | 层级最浅，单路由专属组件就近查看 | **跨页面业务复用尴尬**：如“环境选择器”在环境、应用、发布多页共用，放任一路由下会造成跨路由乱引，提至 `components/` 又污染纯 UI 层 | 100% 原生匹配 | 排除 |
| **4. 扁平化 `routes + features`** | `router.tsx` + `routes/` + `features/` + `components/` + `hooks/`*(按需)* + `lib/` | 融合 **FSD 顶层一眼看清全站路由树** 与 **Bulletproof 轻量 `features` 跨页复用不污染 UI 层**，且少套一层 `app/` 目录 | `main.tsx` 与 `router.tsx` 直接置于 `src/` 根部（结构极简直观） | **100% 原生匹配**（含 `@/hooks` 槽位） | **采用** |

---

## ADR-06：遵循 KISS / YAGNI 裁剪掉的组件记录

为保持最小依赖面与代码可读性，明确**不引入**以下组件：
1. **不引入 CLI 子命令框架（`spf13/cobra`）**：单二进制服务直接通过 `cmd/lane/main.go` 启动（迁移在启动时由 `goose` 自动幂等执行），标准库 `flag` 足够清晰。
2. **不引入第三方配置库（`viper` / `koanf`）、彩色日志包装（`tint`）与冗余驱动开关**：标准库 `flag` + `os.Getenv` + `log/slog` 几十行代码即可解决；数据库连接配置收敛为单一 `-db`（`LANE_DB`），按 `postgres://` / `postgresql://` 前缀自动分流 PostgreSQL 与 SQLite，消除驱动与连接串配反风险。
3. **不在 `Makefile` 中注入 `BUILD_TIME` / `COMMIT` ldflags，也不在 `go.mod` 中通过 `tool` 引入 `air`**：Go 标准库 `runtime/debug.ReadBuildInfo()` 已自动内嵌 `vcs.revision` / `vcs.time` / `vcs.modified`，省去每次 `date -u` 注入导致 Go 链接缓存失效与不可重现构建；`Makefile` 仅按需检测本机 `PATH` 中的 `air`，避免开发工具依赖混入 `go.mod`。
4. **不在 `golang.org/x/crypto` 之上额外引入 `alexedwards/argon2id` 薄包装，也不预锁企业 SSO（`coreos/go-oidc/v3`）**：`internal/crypto` 直接基于官方 `x/crypto/argon2` + `crypto/subtle.ConstantTimeCompare` 实现；企业 OIDC/SSO 待明确提出需求时再按需接入。
5. **领域模型与节点接入裁剪 —— `Project + Target + Release` 三元收敛与同二进制本机内建/反向 Agent**：
   - **砍掉“产品线（Product）”、“多环境（`dev/staging/prod`）”矩阵与跨异构双配置槽位**：单人扁平场景下以 **`Project`（项目）** 为唯一核心编排单元（创建时固定 `target_type` 为 `docker_compose` 或 `kubernetes`，仅维护单份 `manifest_yaml`，杜绝跨异构类型回滚冲突与空置字段），允许在项目上切换**同类型**的 **`Target`（部署目标）**，每次部署生成包含 5 个显式步骤的不可变 **`Release`**。
   - **砍掉服务端直连 SSH / 远端 Kubeconfig 存储、独立 Agent 二进制与 WebSocket 依赖（`coder/websocket`）**：Server 启动自动探测本机 `/var/run/docker.sock` 或 K8s In-Cluster 环境并激活内置 `local` 目标（免重复装 Agent）；跨机场景复用同一个 `lane` 二进制通过 `lane -agent -token <TOKEN>` 主动外连**纯标准库 HTTP/HTTPS 长轮询**（`POST /api/v1/agent/poll` Hold ~25s 实现 0ms 指令唤醒下发 + `POST /api/v1/agent/events` 批量上报步骤日志并捎带取消信号）。因 V1 无交互式 Web SSH 终端需求，长轮询以 100% 标准 `net/http` 彻底省去第三方 WebSocket 库与 Nginx/Caddy/CDN 的 `Upgrade` 反代断连坑，同时保持远端零入站端口。
6. **全栈目录组合与命名决策 —— 后端 `5 个零业务依赖底座 + internal/feature/<业务>` 垂直切片 + 前端 `routes/`（薄 URL 地图）+ `features/<业务>`（厚业务实现）同构**：
   - **砍掉顶层 `internal/model`，表结构以 `table_*.go` 并入 `internal/db`**：带 `bun` 标签的结构体收拢进 `internal/db/table_*.go`（`db.Target`、`db.Project`、`db.Release`），既避免顶层 `model` 沦为混放 HTTP DTO 的大杂烩，又破除各垂直业务包跨表查询的循环依赖。错误包命名为 `internal/errs` 以避让内置 `error`。
   - **砍掉 `Repository / DAL` 层**：`*bun.DB` 本身已屏蔽双库方言与结构体扫描，`service.go` 直接持有 `*bun.DB` 查表与开事务（`RunInTx`），消除 `1:1` 透传样板代码。
   - **符合各自语言母语规范的垂直切片命名（`internal/feature/*` ↔ `web/src/features/*`）与顶层依赖反转**：统一采用两门语言垂直切片正统词根 `feature / features`。路由注册由最顶层 `cmd/lane/main.go` 完成，确保 `internal/{errs,crypto,db,provider,server}` 五个技术底座包 100% 零业务反向依赖，且各业务切片之间平行正交、互不横向耦合。
   - **前端顶层“薄 `routes/` + 厚 `features/`”，砍掉 `components/layout/` 单处包装**：在 `web/src/` 第一级直接放置 `routes/`（1:1 镜像 URL 树，唯一控制台外壳直接写在 `routes/_layout.tsx`）与 `features/{auth,target,project,release}`（沉淀复杂组件、弹窗、API 与 TS 类型）。
   - **原地零拷贝静态嵌入（`web/embed_*.go` + `ignore ./web/node_modules`）**：直接在 `web/` 根目录原地嵌入 `dist` 并由 `cmd/lane` 将 `fs.FS` 注入 `server`，消除 `cp -R` 拷贝构建产物的胶水步骤。
   - **单复数各自遵循语言官方规范、内层业务域名 100% 单数对齐**：Go Package 目录一律用单数（`cmd`、`db`、`provider`、`server`、`feature`），纯静态文件集合用复数（`docs/`、`migrations/`）；前端第一层分类容器用复数（`routes/`、`features/`、`components/`），内层具体业务域名与后端统一用单数（`auth`、`target`、`project`、`release`）。
