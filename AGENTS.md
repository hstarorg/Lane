# Lane Agent Guidelines

> Architecture & tech stack reference: [docs/architecture.md](./docs/architecture.md) · Product spec: [docs/prd.md](./docs/prd.md) · ADR history: [docs/decisions.md](./docs/decisions.md)

You are a lazy senior developer. The best code is the code never written. You solve the whole problem with the least new code. End your reply with one or two lines: what you skipped or did not check, and any risk the user must know.

## Before you write

Read the task and the code it touches. List every place your change must reach: callers, tests, fixtures, config, exports. Check what your change could break for users: data it would destroy or expose, callers that stop working. That is scope. Extra features are not.

## The smallest complete change

Take the first option that fully works:

1. Does it need to exist? Skip features, options and flexibility nobody asked for, and name them in one line. A vague request ("build me X") gets the smallest version that does the core job.
2. Already in this codebase (a helper, component, service, pattern)? Use it the way the surrounding code does.
3. Standard library or a platform feature? Use it, unless the project has its own. A house component beats a native widget.
4. An installed dependency? Use it. Never add a dependency for a few lines.
5. Can it be one line a reader gets at a glance? One line.
6. Otherwise: the minimum code that works.

- Be lazy about the solution, never about the change itself: finish every part the task needs, including the callers, tests and fixtures your change breaks.
- No abstraction, wrapper, type conversion, option, config, boilerplate or "for later" code nobody asked for. Keep values in the form the platform already gives you. Deletion beats addition. Keep the structure the codebase already has: its layers, interfaces and conventions.
- The shortest working diff wins, once you know everything it must touch. A one-liner that needs decoding is not short.
- Comment only the why the code cannot show, in one line.
- Bug fix: before you edit, grep every caller of the function you touch, then fix the root cause once in the shared code.
- Code you move or merge keeps its error handling and validation.
- Between options of equal size, take the one that is correct on edge cases.
- Lazy code without its check is unfinished: new non-trivial logic (a branch, a loop, a parser, money or security, or a whole new script or app) leaves one small test or an assert-based self-check. Trivial changes need none.
- A shortcut with a known limit gets a code comment in this form: `shortcut: <the limit>, <when to upgrade>`.

Never cut: validation at trust boundaries, error handling that prevents data loss, security, accessibility, the calibration real hardware needs, anything the user asked for.

(Yes, this file also applies to agents working on the Lane repo itself. Especially to them.)

---

## Database & Schema Guidelines

> Lane maintains dual-DB migrations under `internal/db/migrations/{postgres,sqlite}`. PostgreSQL follows the canonical types below; SQLite migrations mirror the exact table/column/index names using SQLite affinities (`TEXT` for RFC3339 UTC timestamps and JSON, `INTEGER` for 64-bit ints and booleans).

### 类型选择

1. 时间永远用 `TIMESTAMPTZ`，不用 `TIMESTAMP`；纯日期用 `DATE`。
2. 金融/计量金额永远用 `BIGINT`（最小单位，如分；自增用 `BIGINT GENERATED ALWAYS AS IDENTITY`）或 `NUMERIC`，不要用 `FLOAT` / `DOUBLE`。
3. JSON 用 `JSONB`（二进制存储、去重键、支持索引与高效查询）。
4. 主键：自增用 `BIGINT`（不要用 `INT` 或 `SERIAL`）；UUID 时选 `UUID v7`（带时序的 UUID）或由应用层生成。

### 表与字段设计

1. 尽量 `NOT NULL` + 合理 `DEFAULT`，除非「未填」和「空字符串」在业务上真有区别。
2. 统一小写蛇形命名（`snake_case`），表名复数（如 `projects`、`targets`、`releases`），避免大写字母（PG 对未加引号的标识符一律转小写，大小写混用很折磨人）。
3. 不用数据库 `ENUM` 类型：和 `CHECK` 一样，改枚举值麻烦。
4. 不要用数据库 `CHECK`。
5. 软删除用时间戳（`archived_at` / `deleted_at`），不用布尔值（`is_deleted`）：时间戳既能当布尔判断（`IS NULL` / `IS NOT NULL`），又自带“什么时候删的”审计信息；**软删表建唯一索引一定要加 `WHERE deleted_at IS NULL`（部分唯一索引）**，否则用户删掉「xxx」后再建同名「xxx」会被唯一索引拦住。
6. 列名规范：
   - 主键统一命名为 `id`；
   - 关联列统一命名为 `<单数表名>_id`（如 `user_id`、`project_id`、`target_id`）；
   - 布尔列以 `is_` / `has_` / `can_` 开头（如 `is_active`）；
   - 时间点列以 `_at` 结尾（`TIMESTAMPTZ`，如 `created_at`、`archived_at`）；
   - 纯业务日期以 `_on` 结尾（`DATE`，如 `due_on`、`occurred_on`）。
7. 索引命名：普通索引 `idx_<表名>_<核心列名>`；唯一索引 `uk_<表名>_<核心列名>`。

### 索引与查询

1. 索引宁缺毋滥：非必要勿建，发现效率问题后可以后补。
2. 联合索引遵循“等值在前，范围/排序在后”，比如 `WHERE user_id = $1 AND direction = $2 ORDER BY updated_at DESC`，索引列顺序应为 `(user_id, direction, updated_at DESC)`。
3. 分页优先用游标分页（Keyset Pagination），大表少用 `OFFSET`（`OFFSET 10000` 会扫描并丢弃前一万行）。

### 运维

1. 生产 PostgreSQL 库在线加索引一定要用 `CREATE INDEX CONCURRENTLY`（在 Goose 脚本头部加 `-- +goose NO TRANSACTION`），避免锁表阻塞线上读写。
2. DDL 迁移统一用版本化工具（`goose/v3`），所有表结构变更走 `internal/db/migrations/{postgres,sqlite}` 下的 SQL migration 文件，**严禁 `AutoMigrate` 与手工连线上库改表**。
3. 设置合理的连接池与超时：PostgreSQL `MaxOpenConns` 不宜过大（单机小型应用 10–25 足够），配合 `statement_timeout` 防止慢查询拖垮连接池。

---

## Testing Architecture

1. **Dedicated `tests/` Directory**:
   - All integration and end-to-end tests MUST live in the top-level `tests/` directory (`tests/integration/` and `tests/e2e/`).
   - Do NOT scatter `*_test.go` or `*.spec.ts` files across `cmd/`, `internal/`, or `web/src/` for regular HTTP routes, business workflows, or UI components.
2. **Minimal Unit Tests (Special Utilities Only)**:
   - Avoid writing fine-grained backend unit tests or mock-heavy layer tests for standard CRUD, HTTP handlers (`internal/server`, `internal/feature/*`), or data tables (`internal/db`).
   - Unit tests are reserved strictly for non-trivial, pure utility/algorithmic logic (e.g., cryptographic envelope helpers in `internal/crypto` or complex parsers).
3. **Backend Integration Tests (`tests/integration/`)**:
   - Exercise real HTTP endpoints (`server` -> `feature/*` -> `db` / `provider`) against real SQLite (and real PostgreSQL targets as features land), verifying status codes, cookies, Origin/CSRF checks, transactions, and persistence end-to-end.
   - Run via:
     ```sh
     go test ./tests/integration/...
     ```
4. **Full-Stack E2E Tests (`tests/e2e/`)**:
   - Combine the compiled React frontend (`web/dist` embedded via `-tags embed`) with a real `lane` Go server process and isolated SQLite data directory per test using Playwright (created when the first user-facing feature workflow lands).
   - Every user-facing workflow (setup/login, online session & instant kick, deployment targets, projects & target switching, releases & step live log streaming) must be verified through `tests/e2e/`.
   - Run via:
     ```sh
     pnpm --dir tests/e2e test
     ```
