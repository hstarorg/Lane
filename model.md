# Lane 实体与数据模型设计规范（Entity Model）

> **上游需求基准**：[prd.md](./prd.md)  
> **架构与目录规范**：[docs/architecture.md](./docs/architecture.md)  
> **数据库设计铁律**：[AGENTS.md](./AGENTS.md)

本文档定义 Lane V1 的完整领域实体、双库（PostgreSQL / SQLite）表结构、完整基准 DDL、索引与游标分页契约、状态机及纯内存运行时模型，作为 `internal/db/migrations/{postgres,sqlite}` 与 `internal/db/table_*.go` 的唯一落库基准。

---

## 1. 数据库规范对齐清单与双库类型映射

1. **类型选择**：
   - 时间点一律使用 `TIMESTAMPTZ`（绝不用 `TIMESTAMP`）；纯业务日期使用 `DATE`；
   - 整数主键与序号一律使用 `BIGINT`（自增主键采用 `BIGINT GENERATED ALWAYS AS IDENTITY`，绝不用 `INT`、`SERIAL` 或 `FLOAT/DOUBLE`）；
   - 结构化扩展数据一律使用 `JSONB`（默认 `'{}'::jsonb`）。
2. **表与字段规范**：
   - 全小写 `snake_case`，**表名全部复数**（`users`、`sessions`、`targets`、`projects`、`releases`、`release_steps`，共 **6 张表**）；
   - **零数据库 `ENUM` 类型、零数据库 `CHECK` 约束**；
   - **严格 `NOT NULL` + 合理 `DEFAULT`**：仅当 `NULL` 在业务上明确代表“事件尚未发生”（`deleted_at`、`last_seen_at`、`started_at`、`finished_at`）或“不存在关联实体”（`sessions.user_id` 未登录匿名态、`current_release_id`）时才允许可空；
   - **会话表采用业界标准 6 列关系+KV 结构**：`sessions`（`id`, 可空 `user_id`, `token_hash`, `data JSONB`, `expires_at`, `created_at`）仅存放**当前有效会话**（登出、踢人或过期直接物理 `DELETE`；登录、登出、踢人及请求来源 IP/UA 统一记录到 `slog` 结构化日志）；
   - **业务主数据软删除与部分唯一索引**：需保留历史发布关联的 `targets`、`projects` 采用 `deleted_at TIMESTAMPTZ` 软删除，其上唯一索引强制附加 **`WHERE deleted_at IS NULL`**；
   - **列名准则**：主键统一 `id`；外键统一 `<单数表名>_id`（`user_id`、`target_id`、`project_id`、`release_id`、`current_release_id`）；状态与连接模式统一用可读字符串（如 `mode`、`state`、`status`）替代布尔列；时间点列以 `_at` 结尾。
3. **索引、查询与运维规范**：
   - **命名严格统一**：普通索引 `idx_<表名>_<核心列名>`，唯一索引 `uk_<表名>_<核心列名>`；
   - **索引宁缺毋滥 & 等值在前排序在后**：全库 6 张表仅 **9 个**索引；列表统一采用**游标分页（Keyset Pagination）**，禁用大偏移 `OFFSET`；
   - **迁移与运维**：所有 DDL 走 `goose` SQL 文件；存量生产 PostgreSQL 表后续新增索引必须使用 `-- +goose NO TRANSACTION` + `CREATE [UNIQUE] INDEX CONCURRENTLY`；PostgreSQL 连接池默认 `MaxOpenConns = 20` + `statement_timeout = 15s`。

### 双库与 Go 类型映射表

| 语义类型 | PostgreSQL 基准类型 | SQLite 等价映射类型 | Go (`internal/db/table_*.go`) |
| :--- | :--- | :--- | :--- |
| **自增主键** | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `INTEGER PRIMARY KEY` | `int64` (`bun:"id,pk,autoincrement"`) |
| **64 位整数 / 外键** | `BIGINT NOT NULL` (或可空 `BIGINT`) | `INTEGER NOT NULL` (或可空 `INTEGER`) | `int64` / `*int64` |
| **文本** | `TEXT NOT NULL DEFAULT ''` | `TEXT NOT NULL DEFAULT ''` | `string` |
| **布尔值 (`is_*`)** | `BOOLEAN NOT NULL DEFAULT FALSE` | `INTEGER NOT NULL DEFAULT 0` | `bool` |
| **时间点 (`*_at`)** | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` (或可空) | `TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))` (或可空) | `time.Time` / `*time.Time` (统一 UTC) |
| **JSON 文档** | `JSONB NOT NULL DEFAULT '{}'::jsonb` | `TEXT NOT NULL DEFAULT '{}'` | 具名 Struct 或 `map[string]string` (`bun:"type:jsonb"`) |

---

## 2. 全局实体关系图（ER Diagram）

```mermaid
erDiagram
    users |o--o{ sessions : "user_id"

    targets ||--o{ projects : "target_id"
    targets ||--o{ releases : "target_id"

    projects ||--o{ releases : "project_id"
    projects |o--o| releases : "current_release_id"

    releases ||--|{ release_steps : "release_id"

    users {
        bigint id PK
        text username UK
        text password_hash
        timestamptz created_at
        timestamptz updated_at
    }

    sessions {
        bigint id PK
        bigint user_id FK
        text token_hash UK
        jsonb data
        timestamptz expires_at
        timestamptz created_at
    }

    targets {
        bigint id PK
        text name UK
        text target_type
        text mode
        text token_hash UK
        jsonb agent_info
        timestamptz last_seen_at
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    projects {
        bigint id PK
        text name UK
        text display_name
        text description
        text target_type
        bigint target_id FK
        text state
        text manifest_yaml
        text k8s_namespace
        jsonb env_vars
        text secrets_encrypted
        bigint current_release_id
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    releases {
        bigint id PK
        bigint project_id FK
        bigint target_id FK
        bigint seq
        text version
        text note
        text status
        text snapshot_manifest
        text snapshot_k8s_namespace
        jsonb snapshot_env_vars
        text error_message
        timestamptz started_at
        timestamptz finished_at
        timestamptz created_at
    }

    release_steps {
        bigint id PK
        bigint release_id FK
        bigint step_order
        text step_key
        text step_name
        text status
        text error_message
        text log_text
        timestamptz started_at
        timestamptz finished_at
        timestamptz created_at
    }
```

---

## 3. 持久化实体表详细定义

### 3.1 `users` —— 系统唯一主人账号表

单人系统仅在首次启动 `/setup` 时写入唯一一条主人记录。

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 主键 |
| `username` | `TEXT NOT NULL` | `string` | 登录用户名（2~32 字符） |
| `password_hash` | `TEXT NOT NULL` | `string` | Argon2id PHC 编码哈希字符串 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 更新时间 |

- **索引**：
  - `uk_users_username`：`UNIQUE (username)`

---

### 3.2 `sessions` —— 标准在线会话表（支持匿名态扩展与按人统计）

对齐业界标准关系型 Session 表结构（如 Laravel `sessions` / Spring Session JDBC）：独立可空 `user_id` 支撑按人统计与一键踢人，`data JSONB` 支撑动态会话键值存取，常规只读请求零数据库写入。

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 会话主键（供在线会话列表展示及指定 ID 立即关闭） |
| `user_id` | `BIGINT REFERENCES users(id)` | `*int64` | 已登录用户 ID；**未登录匿名会话为 `NULL`** |
| `token_hash` | `TEXT NOT NULL` | `string` | Cookie Token 的 `SHA-256` Hex 摘要（库内不存明文） |
| `data` | `JSONB NOT NULL DEFAULT '{}'::jsonb` | `map[string]any` | 动态会话上下文键值袋（SQLite 为 `TEXT NOT NULL DEFAULT '{}'`） |
| `expires_at` | `TIMESTAMPTZ NOT NULL` | `time.Time` | 过期时间（匿名会话短 TTL 如 30m；登录会话长 TTL 如 7~30d） |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |

- **索引**：
  - `uk_sessions_token_hash`：`UNIQUE (token_hash)` —— 每次请求中间件 `O(log N)` 只读点查；
  - `idx_sessions_user_id`：`(user_id, expires_at) WHERE user_id IS NOT NULL` —— 部分联合索引（匿名会话不占此索引空间），直接走 **Index-Only Scan** 支撑按人头统计活跃会话、查询用户在线设备与按用户全踢。
- **生命周期与匿名会话契约**：
  - **懒创建（Lazy Creation）**：未登录访客仅在服务端确实需要写入受信短期状态（如 OAuth `state`、验证码挑战）时才 `INSERT` `user_id = NULL` 的行，普通匿名访问绝不写库建空行（防爬虫撑爆表）；
  - **登录轮换（防 Session Fixation 会话固定攻击）**：登录成功时，按需提取旧匿名会话 `data` 并 **`DELETE` 旧匿名行**，重新生成全新随机 Token `INSERT` 一条 `user_id = <uid>` 的新行下发 Cookie；
  - **立即关闭（踢人）/ 登出**：直接执行 `DELETE FROM sessions WHERE id = $1`（按人全踢：`DELETE FROM sessions WHERE user_id = $1`），同步断开内存中绑定该 `session_id` 的活跃 SSE 连接，并定期清理过期行（`WHERE expires_at <= NOW()`）。

---

### 3.3 `targets` —— 部署目标表（内置 Local + 远端反向 Agent）

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 主键 |
| `name` | `TEXT NOT NULL` | `string` | 目标唯一名称（如 `local-docker`、`local-k8s`、`hk-vps`） |
| `target_type` | `TEXT NOT NULL` | `TargetType` | `'docker_compose'` \| `'kubernetes'` |
| `mode` | `TEXT NOT NULL DEFAULT 'agent'` | `TargetMode` | 连接与执行模式：`'local'`（本机进程内直调）\| `'agent'`（远端 HTTP 长轮询反向连入） |
| `token_hash` | `TEXT NOT NULL DEFAULT ''` | `string` | 远端 Agent 连接令牌 `SHA-256` 摘要（内置目标为 `''`） |
| `agent_info` | `JSONB NOT NULL DEFAULT '{}'::jsonb` | `TargetAgentInfo` | 节点上报元信息（`hostname`、`os`、`arch`、`agent_version`、`runtime_version`、`work_dir`） |
| `last_seen_at` | `TIMESTAMPTZ` | `*time.Time` | 最近一次上线或心跳时间（从未连入为 `NULL`） |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 更新时间 |
| `deleted_at` | `TIMESTAMPTZ` | `*time.Time` | 软删除时间（保留历史 Release 关联） |

- **索引（软删表唯一索引均含 `WHERE deleted_at IS NULL`）**：
  - `uk_targets_name`：`UNIQUE (name) WHERE deleted_at IS NULL`
  - `uk_targets_token_hash`：`UNIQUE (token_hash) WHERE token_hash <> '' AND deleted_at IS NULL`
- **三态派生与类 `cloudflared` 接入契约**：
  - **零脏数据三态派生**（不设落库状态列）：`mode = 'local'` 且本机运行时可用，或内存存在活跃 Agent 会话 → **`online`**；`mode = 'agent'` 且离线且 `last_seen_at IS NULL` → **`waiting`（等待首次接入）**；`mode = 'agent'` 且离线且 `last_seen_at IS NOT NULL` → **`offline`（离线）**；
  - **单 `--token` 自包含编码**：对外展示的安装 Token 将 `{server_url, secret}` 做 Base64URL 编码（库内 `token_hash` 仅存 `SHA-256(secret)`），远端启动仅需 `lane -agent -token <TOKEN>` 单参数（保留 `-server` 可选覆盖）；
  - **运行时能力强校验**：接入时校验 Agent 实测环境与 `targets.target_type` 一致（如 `docker_compose` 目标要求 Agent 具备可用 Docker Compose），不匹配直接拒绝接入；
  - **防同 Token 双机抢线冲突**：Agent 进程启动生成随机 `instance_id`；若检测到另一台不同 `instance_id` 的存活节点正占用同一 Token，向被顶替方返回明确冲突错误码使其停止自动重试并输出告警，防止两台机器误用同一 Token 无限抢线。

---

### 3.4 `projects` —— 项目核心工作台表（类 Dockge 可随时编辑保存）

创建时仅锁定 `name` 与 `target_type` 两项固有基因；其余投递位置（同类型 `target_id`、`k8s_namespace`）与编排配置（`manifest_yaml`、`env_vars`、`secrets_encrypted`）均作为项目的**当前工作区配置**支持随时编辑保存，点击发布时自动拍照固化进单次 `releases`。

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 主键 |
| `name` | `TEXT NOT NULL` | `string` | **固有属性（创建后不可变）**：项目唯一短名（直映射 `docker compose -p <name>` 与 `lane.io/project=<name>`） |
| `display_name` | `TEXT NOT NULL DEFAULT ''` | `string` | 项目属性：界面展示名（为空时回退展示 `name`） |
| `description` | `TEXT NOT NULL DEFAULT ''` | `string` | 项目属性：项目描述 |
| `target_type` | `TEXT NOT NULL` | `TargetType` | **固有属性（创建后不可变）**：`'docker_compose'` \| `'kubernetes'` |
| `target_id` | `BIGINT NOT NULL REFERENCES targets(id)` | `int64` | 可切换投递目标：当前选中的同类型部署目标 ID |
| `state` | `TEXT NOT NULL DEFAULT 'inactive'` | `ProjectState` | 当前运行生命周期状态：`'inactive'`（未部署/已释放）\| `'running'`（运行中）\| `'stopped'`（已停止）；**软删项目前须处于 `'inactive'` 状态** |
| `manifest_yaml` | `TEXT NOT NULL DEFAULT ''` | `string` | 工作区配置：当前编排清单（Compose YAML 或 K8s 多文档 YAML） |
| `k8s_namespace` | `TEXT NOT NULL DEFAULT 'default'` | `string` | 可切换投递命名空间：K8s 目标 Namespace（**支持换 NS 部署**，语义与切换 `target_id` 一致：不跨 NS 隐式销毁旧 NS 已运行资源） |
| `env_vars` | `JSONB NOT NULL DEFAULT '{}'::jsonb` | `map[string]string` | 工作区配置：当前明文环境变量键值对 |
| `secrets_encrypted` | `TEXT NOT NULL DEFAULT ''` | `string` | 工作区配置：AES-256-GCM 加密的当前机密变量 JSON 密文（全库唯一机密落点，无机密时为 `''`） |
| `current_release_id` | `BIGINT` | `*int64` | 状态指针：最近一次发布成功的 `releases.id`（不加物理反向外键以避免循环依赖；执行非发布操作 `down` 释放实例成功后置 `NULL`） |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |
| `updated_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 配置最后保存时间（若晚于 `current_release.created_at`，前端可提示“工作区有未发布变更”） |
| `deleted_at` | `TIMESTAMPTZ` | `*time.Time` | 软删除时间 |

- **索引**：
  - `uk_projects_name`：`UNIQUE (name) WHERE deleted_at IS NULL`
  - `idx_projects_target_id`：`(target_id) WHERE deleted_at IS NULL` —— 删除 Target 前快速检查是否存在关联活跃项目。

---

### 3.5 `releases` —— 不可变发布单快照表

**专指版本发布上线**（涵盖首次部署、暂停态重新拉起 `start`、拉取最新镜像或改配更新 `update`；日常实例操控 `restart / stop / down` **不进此表**，直接走项目运行时控制接口并记入 `slog` 日志）。单次触发仅需传入可选 `version` 与可选 `note`，投递位置与可读配置快照由服务端在创建事务内从 `projects` 工作区自动拍照冻结，仅追加不软删。

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 主键 |
| `project_id` | `BIGINT NOT NULL REFERENCES projects(id)` | `int64` | 所属项目 ID |
| `target_id` | `BIGINT NOT NULL REFERENCES targets(id)` | `int64` | 本次实际投递的目标 ID 快照 |
| `seq` | `BIGINT NOT NULL` | `int64` | 项目内递增发布序号（`1, 2, 3...`，兼作项目内游标分页键） |
| `version` | `TEXT NOT NULL DEFAULT ''` | `string` | 版本标识 / 镜像 Tag（未填时由服务层写入 `r<seq>`） |
| `note` | `TEXT NOT NULL DEFAULT ''` | `string` | 发布备注 |
| `status` | `TEXT NOT NULL DEFAULT 'pending'` | `ReleaseStatus` | `'pending'` \| `'running'` \| `'succeeded'` \| `'failed'` \| `'canceled'` |
| `snapshot_manifest` | `TEXT NOT NULL DEFAULT ''` | `string` | 冻结的 `manifest_yaml` 快照（供历史对比与一键载入回编辑器） |
| `snapshot_k8s_namespace` | `TEXT NOT NULL DEFAULT 'default'` | `string` | 冻结的 `k8s_namespace` 快照 |
| `snapshot_env_vars` | `JSONB NOT NULL DEFAULT '{}'::jsonb` | `map[string]string` | 冻结的明文环境变量快照（不拷贝机密密文，缩小敏感数据暴露面） |
| `error_message` | `TEXT NOT NULL DEFAULT ''` | `string` | 失败或取消摘要 |
| `started_at` | `TIMESTAMPTZ` | `*time.Time` | 开始执行时间 |
| `finished_at` | `TIMESTAMPTZ` | `*time.Time` | 结束时间 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |

- **索引（遵循“宁缺毋滥”与“等值在前、排序在后”）**：
  - `uk_releases_project_id_seq`：`UNIQUE (project_id, seq DESC)` —— **一索引三用**：① 保证项目内序号唯一；② `MAX(seq)` 取下一序号直接命中索引首项；③ 直接支撑项目发布历史游标分页；
  - `uk_releases_project_id_status`：`UNIQUE (project_id) WHERE status IN ('pending', 'running')` —— 数据库级原子并发互斥锁，阻止同一项目并发发版或发版中并发停止。

---

### 3.6 `release_steps` —— 发布步骤与归档日志表

| 列名 | PostgreSQL 类型与约束 | Go 类型 | 说明 |
| :--- | :--- | :--- | :--- |
| `id` | `BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY` | `int64` | 主键 |
| `release_id` | `BIGINT NOT NULL REFERENCES releases(id)` | `int64` | 所属发布单 ID |
| `step_order` | `BIGINT NOT NULL` | `int64` | 步骤顺序号（`1..5`） |
| `step_key` | `TEXT NOT NULL` | `string` | 固定 5 步标识（`preflight` / `prepare` / `pull` / `apply` / `verify`） |
| `step_name` | `TEXT NOT NULL` | `string` | 步骤展示名 |
| `status` | `TEXT NOT NULL DEFAULT 'pending'` | `StepStatus` | `'pending'` \| `'running'` \| `'succeeded'` \| `'failed'` \| `'skipped'` \| `'canceled'` |
| `error_message` | `TEXT NOT NULL DEFAULT ''` | `string` | 步骤错误原因 |
| `log_text` | `TEXT NOT NULL DEFAULT ''` | `string` | 步骤进入终态时一次性刷盘的脱敏完整日志（上限 2 MiB） |
| `started_at` | `TIMESTAMPTZ` | `*time.Time` | 开始时间 |
| `finished_at` | `TIMESTAMPTZ` | `*time.Time` | 结束时间 |
| `created_at` | `TIMESTAMPTZ NOT NULL DEFAULT NOW()` | `time.Time` | 创建时间 |

- **索引**：
  - `uk_release_steps_release_id_step_order`：`UNIQUE (release_id, step_order)` —— 唯一约束兼 `WHERE release_id = $1 ORDER BY step_order ASC` 覆盖索引。

---

## 4. 基准 PostgreSQL DDL 与查询/运维契约

### 4.1 PostgreSQL 基准建表 SQL（供 `migrations/postgres/` 直接落地）

```sql
CREATE TABLE users (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username      TEXT        NOT NULL,
    password_hash TEXT        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_users_username ON users (username);

CREATE TABLE sessions (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    BIGINT      REFERENCES users(id),
    token_hash TEXT        NOT NULL,
    data       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_sessions_token_hash ON sessions (token_hash);
CREATE INDEX idx_sessions_user_id ON sessions (user_id, expires_at) WHERE user_id IS NOT NULL;

CREATE TABLE targets (
    id           BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name         TEXT        NOT NULL,
    target_type  TEXT        NOT NULL,
    mode         TEXT        NOT NULL DEFAULT 'agent',
    token_hash   TEXT        NOT NULL DEFAULT '',
    agent_info   JSONB       NOT NULL DEFAULT '{}'::jsonb,
    last_seen_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_targets_name ON targets (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX uk_targets_token_hash ON targets (token_hash) WHERE token_hash <> '' AND deleted_at IS NULL;

CREATE TABLE projects (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name               TEXT        NOT NULL,
    display_name       TEXT        NOT NULL DEFAULT '',
    description        TEXT        NOT NULL DEFAULT '',
    target_type        TEXT        NOT NULL,
    target_id          BIGINT      NOT NULL REFERENCES targets(id),
    state              TEXT        NOT NULL DEFAULT 'inactive',
    manifest_yaml      TEXT        NOT NULL DEFAULT '',
    k8s_namespace      TEXT        NOT NULL DEFAULT 'default',
    env_vars           JSONB       NOT NULL DEFAULT '{}'::jsonb,
    secrets_encrypted  TEXT        NOT NULL DEFAULT '',
    current_release_id BIGINT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at         TIMESTAMPTZ
);
CREATE UNIQUE INDEX uk_projects_name ON projects (name) WHERE deleted_at IS NULL;
CREATE INDEX idx_projects_target_id ON projects (target_id) WHERE deleted_at IS NULL;

CREATE TABLE releases (
    id                     BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    project_id             BIGINT      NOT NULL REFERENCES projects(id),
    target_id              BIGINT      NOT NULL REFERENCES targets(id),
    seq                    BIGINT      NOT NULL,
    version                TEXT        NOT NULL DEFAULT '',
    note                   TEXT        NOT NULL DEFAULT '',
    status                 TEXT        NOT NULL DEFAULT 'pending',
    snapshot_manifest      TEXT        NOT NULL DEFAULT '',
    snapshot_k8s_namespace TEXT        NOT NULL DEFAULT 'default',
    snapshot_env_vars      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    error_message          TEXT        NOT NULL DEFAULT '',
    started_at             TIMESTAMPTZ,
    finished_at            TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_releases_project_id_seq ON releases (project_id, seq DESC);
CREATE UNIQUE INDEX uk_releases_project_id_status ON releases (project_id) WHERE status IN ('pending', 'running');

CREATE TABLE release_steps (
    id            BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    release_id    BIGINT      NOT NULL REFERENCES releases(id),
    step_order    BIGINT      NOT NULL,
    step_key      TEXT        NOT NULL,
    step_name     TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'pending',
    error_message TEXT        NOT NULL DEFAULT '',
    log_text      TEXT        NOT NULL DEFAULT '',
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE UNIQUE INDEX uk_release_steps_release_id_step_order ON release_steps (release_id, step_order);
```

### 4.2 游标分页（Keyset Pagination）与在线运维契约

1. **游标分页标准写法（禁用大页码 `OFFSET`）**：
   - 查询某项目的发布历史（首屏不传 `before_seq`，翻页传上一页末条的 `seq`）：
     ```sql
     SELECT * FROM releases
     WHERE project_id = $1 AND ($2::bigint = 0 OR seq < $2)
     ORDER BY seq DESC
     LIMIT $3; -- 直接命中 uk_releases_project_id_seq，零行扫描丢弃
     ```
2. **存量生产表在线加索引铁律**：
   - 初始化建空表（`00001`）可在常规事务内建索引；**后续版本对已上线存量 PostgreSQL 表新增任何索引，必须拆为独立 Goose 迁移文件并声明 `-- +goose NO TRANSACTION` + `CREATE [UNIQUE] INDEX CONCURRENTLY`**，严禁锁表阻塞读写。
3. **连接池与慢查询熔断**：
   - PostgreSQL 连接池默认固定 `MaxOpenConns = 20`、`MaxIdleConns = 5`、`ConnMaxLifetime = 30m`，并在连接级默认注入 `statement_timeout = 15s`（若 DSN 未显式覆盖），防止异常慢查询耗尽连接池。

---

## 5. 核心状态机与纯内存运行时模型

### 5.1 `Release` 与 `ReleaseStep` 联动状态机

```mermaid
stateDiagram-v2
    [*] --> pending : 创建 Release (事务内冻结快照 + 初始化全部 pending 步骤)
    pending --> running : Executor 拾取任务，置 Step 1 为 running
    pending --> canceled : 尚未开始即人工取消 (所有 pending 步骤置为 canceled)

    running --> succeeded : 最后一步 succeeded (同步更新 projects.current_release_id)
    running --> failed : 某一步 failed 或 Agent 掉线超时 (后续 pending 步骤全部批量置为 skipped)
    running --> canceled : 人工取消中断当前步骤 (当前步骤置为 canceled，后续 pending 步骤置为 skipped)
```

- **项目状态与生效版本联动更新**：
  - `Release` 执行 `succeeded` 时：事务内更新 `projects.state = 'running'`、`projects.current_release_id = release.id`；若 `failed` 或 `canceled` 则保持原值不变；
  - 非发布的实例管控动作（直接调运行时接口，不写 `releases` 表）：`restart` 成功后保持 `state = 'running'`；`stop` 成功后置 `state = 'stopped'`（保留 `current_release_id` 不变）；`down` 成功后置 `state = 'inactive'`、`current_release_id = NULL`。
- **同项目操作内存互斥锁**：`internal/provider` 维护按 `projectID` 索引的内存互斥锁，`Release` 异步执行与 `restart / stop / down` 实例操控均须先获取该锁（冲突返回 `409 Conflict`），防止发版途中并发触发 `down` 造成目标状态撕裂。
- **进程启动孤儿任务自愈**：启动时将崩溃残留的 `status IN ('pending', 'running')` 记录统一收敛为 `failed`（`error_message = 'server restarted during execution'`），释放 `uk_releases_project_id_status` 互斥锁。

### 5.2 纯内存运行时对象（不落库，保护 SQLite 单写者吞吐）

1. **`AgentHub`（`internal/provider/tunnel.go`）**：按 `targetID` 维护活跃 Agent 会话（含 `instance_id`、在线租约 TTL）与长轮询等待队列（`POST /api/v1/agent/poll` 鉴权与节流刷新 `last_seen_at` 后**立即释放 DB 连接**，再在纯内存 `select` 中挂起最多 ~25s 等待指令下发；`POST /api/v1/agent/events` 接收步骤状态/日志批次并在响应中捎带 `cancel` 信号）；目标 `waiting / online / offline` 三态实时由内存会话租约与 `last_seen_at` 派生（不存库防崩溃脏状态）；重置令牌或软删 Target 时立即调用 `Disconnect(targetID)` 取消挂起中的长轮询上下文并清除会话。
2. **`LiveLogStream`（`internal/feature/release/logstream.go`）**：按 `releaseID` 缓存执行中步骤的脱敏日志行并通过 SSE 广播；每个 SSE 订阅绑定 `sessionID`，当会话被踢下线（`DELETE FROM sessions WHERE id = $1`）时同步调用 `KickSession(sessionID)` 即刻掐断活跃日志流。
