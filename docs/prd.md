# Lane 产品需求文档（PRD · V1）

## 1. 产品定位与核心理念

**Lane** 是一个面向**个人开发者 / 独立运维者（单人使用）**的轻量级自托管**项目部署与发布平台**（融合 **Dockge** 的单文件直觉编排体验与 **Cloudflare Tunnel** 的反向免开端口节点接入能力，统一支持 **Docker Compose** 与 **Kubernetes**）。

五大核心设计原则：
1. **单人系统，零权限包袱**：全系统仅一个主人账号（首次启动 `/setup` 初始化），无多用户管理、无角色（RBAC）与审批流。
2. **基于数据库的在线会话（多端可视、立即踢人）**：支持多设备登录，所有活跃会话透明落库；随时查看在线设备并**一键立即关闭（踢下线）**，下一请求即刻失效。
3. **本机自动内建 + 远端反向 Agent（纯标准 HTTP/HTTPS 长轮询心跳）**：
   - **本机零重复安装**：Lane Server 部署在 Docker 中（挂载 `docker.sock`）自动内置本机 Compose 部署目标；部署在 K8s 集群中（In-Cluster）自动内置当前 K8s 集群部署目标——**单机/单集群场景开箱即用，无需额外部署 Agent**；
   - **跨机反向连接**：仅在接入其他外部主机或集群时，使用**同一个 `lane` 二进制/镜像以 Agent 模式（`lane -agent -token <TOKEN>`）**主动通过标准 HTTP/HTTPS 长轮询心跳连回 Server（无需额外配置反向代理 WebSocket `Upgrade`，天然穿透各类网关与 CDN），目标端无需开放任何入站防火墙端口。
4. **以项目（Project）为核心，无“多环境”概念，单编排文件驱动**：
   - 一句话模型：**“把一个项目（`Project`）通过一次发布（`Release` + `Steps`）部署到指定目标（`Target`）”**；
   - 取消 `dev / staging / prod` 多环境矩阵，直接在 **项目（Project）上选择或切换部署目标（Target）**；
   - 贴合 90%“发一个单服务项目”的直觉（新建时默认填充填好镜像和端口的极简单服务 YAML 模板），同时天然兼容多组件项目（如 `api + worker + redis`）：**Docker Compose 目标**由单份 `compose.yaml`（原生 `docker compose -p <project>`）驱动，**Kubernetes 目标**对等地由单份多文档 `manifest.yaml`（`---` 分隔，自动注入统一标签 `lane.io/project=<project>`）驱动。
5. **清晰区分“版本发布（Release）”与“实例管控（Runtime Actions）”**：
   - **产生 `Release`**：项目的**首次部署（Deploy）、暂停后启动（Start）、拉新镜像与改配更新（Update）**本质均是交付版本上线，统一生成不可变 `Release` 记录并推进固定 **5 个步骤**（`探活 → 渲染 → 拉取镜像 → 下发变更 → 健康检查`）；
   - **不产生 `Release`**：对现有运行实例的 **`重启 (Restart)` / `停止 (Stop)` / `释放 (Down)`** 作为纯粹的实例管控操作直接下发执行并更新 `projects.state`（审计记入 `slog` 日志），绝不污染 `releases` 版本历史与 `#seq` 序号。

---

## 2. 明确不做的事（V1 Out of Scope）

- **不做多用户与角色权限系统（RBAC）**：无成员邀请、无用户分组、无生产审批流。
- **不做上层工作空间/产品线文件夹与“多环境（Environment）”矩阵**：扁平管理 `Project`，每个项目直接指向当前选中的 `Target` 并支持随时切换。
- **不做服务端直连 SSH / 远端 Kubeconfig 存储，也不要求目标机开入站端口**。
- **不做源码拉取与镜像构建（CI）**：消费现成镜像，不在平台内跑 `git clone` / `docker build`。
- **不做重型 Helm Chart 仓库托管，也不做黑盒 `compose.yaml -> K8s` 隐式转译**（两端均保持 100% 原生标准 YAML 透明可控）。
- **不做外部 SSO（OIDC / LDAP）与 AWS 专有服务适配**。

---

## 3. 运行拓扑与跨目标对等模型

### 3.1 本机内建 + 远端反向 HTTP 长轮询拓扑

```mermaid
flowchart LR
    Browser["主人浏览器"] -->|"HTTP / HTTPS (Cookie)\nREST + SSE 实时日志"| Server["Lane Server（单二进制）\nSQLite / PostgreSQL"]

    subgraph LOCAL["本机自动内建目标（零额外部署 Agent）"]
        LocalExec["内置 Executor（进程内直调）\n- 挂载 docker.sock -> 自动激活 local-docker\n- 处于 K8s Pod 内 -> 自动激活 local-k8s"]
    end
    Server --- LocalExec

    RemoteCompose["远端 Docker 主机\nlane -agent (同镜像)"] -->|"主动外连 HTTP / HTTPS 长轮询\n(/api/v1/agent/*, 零入站端口)"| Server
    RemoteK8s["其他 K8s 集群\nlane -agent Pod"] -->|"主动外连 HTTP / HTTPS 长轮询\n(/api/v1/agent/*, 零入站端口)"| Server
```

### 3.2 Docker Compose 与 Kubernetes 的 `Project` 1:1 对等设计

| 维度 | Docker Compose 部署目标（参考 Dockge） | Kubernetes 部署目标（K8s 原生对等方案） |
| :--- | :--- | :--- |
| **项目驱动文件** | 单份 **`compose.yaml`**（90% 单 `service`，亦可含多个 `services` / `volumes`） | 单份**多文档 `manifest.yaml`**（默认提供单服务 `Deployment + Service` 极简模板，亦支持 `---` 串联多资源） |
| **环境变量与机密** | 独立 **`.env` 环境变量 / 加密机密面板**（注入 Compose 变量替换与容器环境） | **同一个环境变量 / 加密机密面板**（支持 YAML 内 `${VAR}` 渲染 + 自动生成受管 K8s `Secret` / `ConfigMap`） |
| **项目边界与归属** | 原生 Compose Project（`docker compose -p <project>`，`com.docker.compose.project=<project>`） | 目标 `Namespace` + 下发时自动为所有资源注入统一标签 **`lane.io/project: <project>`** |
| **变更与孤儿清理** | `docker compose -p <project> up -d --remove-orphans`（自动清理已删除的服务） | Server-Side Apply 提交资源 + 按 `lane.io/project=<project>` **自动 Prune 清理已从 YAML 移除的旧资源** |
| **项目就绪判定** | 项目内**所有**服务容器全部 `running`（定义了 `healthcheck` 则全部 `healthy`） | 项目内**所有**工作负载（Deployment / StatefulSet / DaemonSet）全部 Rollout 完成且 Pod `Ready` |

---

## 4. 功能需求详述

### 4.1 单人认证、在线会话与即时踢人（Auth & Online Sessions）

1. **首次启动引导（`/setup`）**：
   - 空库首次访问自动跳转 `/setup` 创建主人账号（Argon2id 密码哈希）；初始化完成后永久锁死 `/setup`。
2. **标准数据库会话机制**：
   - 登录后生成高熵随机 Token，**`sessions` 表采用标准 6 列结构（`id`, 可空 `user_id`, `token_hash`, `data`, `expires_at`, `created_at`）**，通过同源 `HttpOnly; SameSite=Lax` Cookie 携带（`Secure` 按请求实际 HTTPS 协议动态判定，内网纯 HTTP 亦可正常登录）。
   - 常规请求仅做只读校验（零数据库写操作）；登录、登出、踢下线及请求来源 IP / User-Agent 等审计信息统一输出至结构化服务日志（`slog`）。
3. **在线会话列表与立即关闭（踢人）**：
   - 在线会话页列出当前所有未过期的存活会话（会话 ID、登录时间、过期时间，高亮标记 **`当前会话`**）。
   - **立即关闭（踢下线）**：点击任意会话“立即关闭”，直接从数据库物理删除该会话行（`DELETE FROM sessions WHERE id = $1`）；被踢设备下一次任意 HTTP 请求立即返回 `401 Unauthorized`，且正在挂载的 SSE 日志长连接同步主动断开。支持“一键关闭其他全部会话”，修改密码自动清空全部旧会话。

---

### 4.2 部署目标管理（内置 Local 目标 + 远端 Agent 目标）

1. **启动自动探测内置目标（免重复装 Agent）**：
   - Server 启动时检测 `/var/run/docker.sock` 可达且具备 `docker compose` 能力 → 自动注册/激活内置目标 **`local-docker`（类型 `docker_compose`，`mode = 'local'`，常驻 `Online`）**；
   - Server 启动时检测 K8s In-Cluster ServiceAccount 环境可达 → 自动注册/激活内置目标 **`local-k8s`（类型 `kubernetes`，`mode = 'local'`，常驻 `Online`）**；
   - 内置目标在执行 Release 时直接走进程内驱动，零网络开销，不可被误删。
2. **添加外部部署目标（同镜像 `lane -agent` 反向连接）**：
   - 输入目标名称、选择类型（`docker_compose` 或 `kubernetes`），生成自包含高熵 **Agent Token**（Base64URL 编码 `{server_url, secret}`，明文仅展示一次，库内仅存 `SHA-256(secret)` 哈希）及一键复制安装命令（与 Server 共用同一个 `lane` 二进制/镜像）：
     - **远端 Docker 主机**：`docker run -d --restart unless-stopped -v /var/run/docker.sock:/var/run/docker.sock -v /var/lib/lane:/var/lib/lane ... lane -agent -token <TOKEN>`；
     - **远端 K8s 集群**：自包含 `kubectl apply -f - <<'EOF' ... EOF` 清单（单副本 `lane -agent` Deployment + ServiceAccount + RBAC）。
   - **纯标准 HTTP/HTTPS 长轮询心跳与事件回传**：`lane -agent` 复用控制台同一 HTTP/HTTPS 端口，通过长轮询心跳（`POST /api/v1/agent/poll`，无任务时服务端挂起最多约 25s、有发布或启停指令时 0ms 立即唤醒返回）与事件流上报（`POST /api/v1/agent/events` 批量推送步骤状态/日志并在响应中捎带 `cancel` 取消信号）完成通信，免除反向代理 `ws/wss` Upgrade 配置困扰，断网自动退避重连。
   - **重置令牌与即时断连**：重置目标 Token 或删除目标时，服务端立即唤醒并取消该 Agent 当前挂起的长轮询连接，后续请求即刻以 `401` 拒绝。

---

### 4.3 项目管理与同类型部署目标切换（Project & Target Switching）

1. **项目（Project）固定编排类型与单配置模型**：
   - 创建项目时确定编排类型 **`target_type`（`docker_compose` 或 `kubernetes`，创建后固定）**，设置唯一标识 `name`（小写字母/数字/连字符，如 `blog-api`，直接对应 `docker compose -p <name>` 与 `lane.io/project=<name>`）、展示名称与描述。
   - **当前部署目标（`target_id`）**：默认自动选中匹配的内置 `local` 目标，**仅列出并允许切换至相同 `target_type` 的部署目标**（例如从 `local-docker` 切换到 `hk-docker`，或从 `dev-k8s` 切换到 `prod-k8s`）。
   - **单份 `manifest_yaml` 对照编排界面**（不设跨类型双配置槽位，彻底杜绝历史快照类型混杂与回滚冲突）：
     - 主编辑区：该项目唯一的 **`manifest_yaml`** 编辑器（`docker_compose` 项目即标准 `compose.yaml`；`kubernetes` 项目即多文档 K8s YAML + 目标 `k8s_namespace`；新建时提供“快速填入单服务模板”，填镜像与端口即可直接发布）；
     - 侧边/下方区：**`.env` 环境变量与加密机密（Secrets）编辑器**（普通变量明文可见；机密变量 AES-256-GCM 加密存储、只写不回显、日志自动掩码 `***`）。
   - **内置发布变量**：统一支持 `${PROJECT_NAME}`、`${RELEASE_ID}`、`${VERSION}`（每次发布可传入新的镜像版本，或直接按当前 YAML 发布）。
2. **切换目标或 K8s Namespace 的安全默认行为**：
   - K8s 项目同样支持在项目工作区随时修改目标 **`k8s_namespace`**（方便在单集群内先发 `dev` 命名空间验证、再切 `prod` 命名空间上线）；同一次发布内的孤儿资源 Prune 严格限定在当次目标 `(target_id, snapshot_k8s_namespace)` 范围内执行；
   - 在项目上切换同类型 `target_id` 或切换 `k8s_namespace` 仅影响下一次新发起的 Release，**不会跨机器或跨 Namespace 隐式停止/删除旧位置上仍在运行的容器/Pod**；每条 Release 均冻结记录实际投递的 `target_id` 与 `snapshot_k8s_namespace` 供历史追溯（软删除项目前必须先执行 `释放 (Down)` 进入 `inactive` 状态）。

---

### 4.4 版本发布与 5 步执行引擎（Release：涵盖首次上线 / 启动 / 更新）

无论项目当前处于 `inactive`（首次部署/释放后重上）、`stopped`（恢复启动）还是 `running`（拉新镜像或修改配置更新），点击发布均生成一条不可变的 **`Release`**（同一 `Project` 同一时刻仅允许 **1 条** `pending / running` 的 Release）：

1. **标准 5 步发布流水（Release Steps）**：

   | 序号 | 步骤标识 | 步骤名称 | `Docker Compose` 动作 | `Kubernetes` 动作 |
   | :---: | :--- | :--- | :--- | :--- |
   | **Step 1** | `preflight` | **前置校验与探活** | 校验目标在线、Docker & Compose 就绪、项目目录 `/var/lib/lane/projects/<project>` 可写 | 校验目标在线、K8s API 可达、仅含合法 Namespaced 资源、目标 Namespace 就绪 |
   | **Step 2** | `prepare` | **配置渲染与机密准备** | 渲染 `compose.yaml` 与 `.env`（`0600` 写入受管项目目录），执行 `docker compose config` 预检 | 渲染所有资源文档并自动注入 `lane.io/project=<project>` 与当次 `lane.io/release-seq=<seq>` 标识，同步受管 `Secret`/`ConfigMap` 并做 Server Dry-Run 预检 |
   | **Step 3** | `pull` | **镜像拉取 / 预检** | 执行 `docker compose pull` 拉取最新目标镜像（拉取失败直接中止，原运行容器不受影响） | 校验所有工作负载镜像引用与前置依赖对象 |
   | **Step 4** | `apply` | **项目变更下发** | 执行 `docker compose -p <project> up -d --remove-orphans` 启动/更新服务并清理孤儿容器 | Server-Side Apply 提交项目内全部资源（自然恢复原副本数或触发滚动升级），并按 `lane.io/project=<project>` 自动 Prune 清理已移除的旧托管资源 |
   | **Step 5** | `verify` | **就绪与健康检查** | 轮询等待项目内全部容器进入 `running / healthy`；异常则抓取失败容器日志尾部报错 | 轮询监听项目内全部 Workload Rollout 完成且 Pod `Ready`；异常则抓取 Pod Events 与容器日志报错 |

2. **实时分步日志流（SSE）与历史配置载入**：
   - 执行过程通过 **SSE** 实时向浏览器推送当前步骤状态与终端输出流，步骤完成后完整日志归档入库（成功后置 `projects.state = 'running'`、`current_release_id = release.id`），支持手动**取消（Cancel）**正在运行的 Release；
   - 历史每条 Release 均保留冻结的 `version`、`snapshot_manifest` 与 `snapshot_env_vars` 供随时查看对比，前端支持一键将任意历史版本的 YAML 载入编辑器后重新发布。

---

### 4.5 项目实例日常管控（Restart / Stop / Down —— 不产生 Release）

针对已部署实例的日常启停操控直接调用项目控制接口（与该项目正在运行的 `Release` 共享内存互斥锁防冲突，操作记录输出至 `slog` 服务日志，**不写入 `releases` 表、不递增 `#seq`**）：

| 实例操作 | `Docker Compose` 执行策略 | `Kubernetes` 对等执行策略 | 成功后 `projects.state` |
| :--- | :--- | :--- | :--- |
| **`restart`（重启）** | 执行 `docker compose -p <project> restart` 原地重启容器 | 为 `lane.io/project=<project>` 下所有 Deployment / StatefulSet 写入重启时间戳注解触发滚动重启 | `'running'` |
| **`stop`（停止）** | 执行 `docker compose -p <project> stop`（仅停进程，保留容器与网络） | 将 `lane.io/project=<project>` 下所有 Deployment / StatefulSet 缩容至 `replicas = 0`、`CronJob` 置 `suspend = true`（保留 Service / LoadBalancer IP / Ingress / PVC） | `'stopped'` |
| **`down`（释放）** | 执行 `docker compose -p <project> down --remove-orphans`（销毁容器与网络释放端口，**默认不带 `-v` 保护数据卷**，保留平台项目配置） | 在目标 Namespace 按 `lane.io/project=<project>` 级联删除受管资源（**默认显式排除 `PVC` 持久化卷**防丢数据，保留平台项目配置），并将 `current_release_id` 置空 | `'inactive'` |

---

## 5. 极简控制台路由地图（对应 `web/src/routes/`）

```text
/setup                     # 首次启动创建主人账号（完成后永久关闭）
/login                     # 登录页
/                          # 全局外壳 (_layout.tsx，默认导向 /projects)
├── /projects              # [主导航 1：项目] 项目列表（当前目标、running/stopped/inactive 状态、当前生效 Release 版本）
├── /projects/:name        # 项目主页（目标/NS 切换 + YAML & .env 编排 + 发布/更新/停止/释放操作 + 历史 Release 记录）
├── /releases/:releaseId   # 发布单详情页（分步进度耗时列表 + 分步实时 SSE 日志终端 + 取消操作）
├── /targets               # [主导航 2：部署目标] 内置 local 节点 + 远端 Agent 节点列表、新增节点一键复制安装命令、重置令牌
└── /settings              # [主导航 3：安全设置] 在线会话列表（立即关闭踢人）与修改密码
```

---

## 6. 核心数据表概览（遵循 [AGENTS.md](../AGENTS.md) 规范）

| 表名 | 核心职责 | 关键字段摘要 |
| :--- | :--- | :--- |
| `users` | 系统唯一主人账号 | `id`, `username`, `password_hash`, `created_at`, `updated_at` |
| `sessions` | 标准在线会话与立即踢人 | `id`, `user_id` *(可空)*, `token_hash`, `data` (`JSONB`), `expires_at`, `created_at` |
| `targets` | 部署目标（内置 Local + 远端 Agent） | `id`, `name`, `target_type` (`docker_compose` \| `kubernetes`), `mode` (`local` \| `agent`), `token_hash`, `agent_info` (`JSONB`), `last_seen_at`, `created_at`, `updated_at`, `deleted_at` |
| `projects` | 项目工作台配置与当前状态 | `id`, `name`, `display_name`, `description`, `target_type`, `target_id`, `state` (`inactive` \| `running` \| `stopped`), `manifest_yaml`, `k8s_namespace`, `env_vars` (`JSONB`), `secrets_encrypted`, `current_release_id`, `created_at`, `updated_at`, `deleted_at` |
| `releases` | 不可变发布单快照 | `id`, `project_id`, `target_id`, `seq`, `version`, `note`, `status`, `snapshot_manifest`, `snapshot_k8s_namespace`, `snapshot_env_vars` (`JSONB`), `error_message`, `started_at`, `finished_at`, `created_at` |
| `release_steps` | Release 5 步执行记录与日志 | `id`, `release_id`, `step_order`, `step_key`, `step_name`, `status`, `error_message`, `log_text`, `started_at`, `finished_at`, `created_at` |
