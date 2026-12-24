# Lane P0 工程初始化执行方案

> **关联文档**：
> - 系统整体架构、分层拓扑与完整目标目录规范：[docs/architecture.md](./docs/architecture.md)
> - 各项技术选型横向对比与裁剪决策记录（ADR）：[docs/decisions.md](./docs/decisions.md)

本文档仅聚焦于 **P0 阶段（首日工程底座初始化）** 的本地环境约束、首日最小落地文件集、核心代码样板、测试验收与未验证风险。

---

## 一、本地环境基线与构建约束

| 工具 | 当前实测版本 | 初始化硬约束 |
| :--- | :--- | :--- |
| **OS / Arch** | `darwin/arm64` | 本地开发为 macOS Apple Silicon，交叉编译需覆盖 `linux/amd64` 与 `linux/arm64` |
| **Go** | `go1.27.4` | `CGO_ENABLED=0` 静态编译；根 `go.mod` 写入 `ignore ./web/node_modules` 屏蔽前端依赖扫描 |
| **Node.js / pnpm** | `v26.14.0` / `12.26.0` | 前端完全收敛于 `web/`，必要时通过 `pnpm.onlyBuiltDependencies` 放行原生包脚本 |
| **GNU Make** | `GNU Make 3.81` | **严禁使用 GNU Make 4.x+ 语法**（如 `&:`、`!=`、跨行 `.ONESHELL`） |

---

## 二、P0 首日实际落地文件范围（零空包 / 零死代码原则）

对照 [docs/architecture.md](./docs/architecture.md) 已锁定的完整技术选型（`echo/v5`、`validator/v10`、`uptrace/bun`、`goose/v3`、`modernc.org/sqlite`、`jackc/pgx/v5`、`internal/errs`）：
- **首日仅创建有真实调用者的最小闭环文件**；
- `validator/v10`、`internal/errs`、`internal/db/errors.go`（`WrapErr`）以及首张表迁移脚本 `00001_*.sql` 随 P1 首个业务切片同步落地——**不在 P0 编写零调用者的空转包装，不预置未挂鉴权的空壳 `ProtectedAPI()`，也不提交 `SELECT 1` 假迁移占用 `goose_db_version` 的 `v1` 版本号**（迁移引擎在 `db_test.go` 中通过 `fstest.MapFS` 实测）。

```text
lane/
├── Makefile                        # 统一开发、构建、测试、交叉编译入口（原地嵌入，零 cp -R 胶水）
├── go.mod                          # module github.com/hstarorg/lane (含 `ignore ./web/node_modules`)
├── go.sum
├── .gitignore                      # 忽略 bin/、tmp/、data/、web/node_modules/、web/dist/
├── docs/
│   ├── architecture.md             # 干净的系统架构与技术选型规范
│   └── decisions.md                # 选型对比与架构决策记录（ADR）
├── cmd/
│   └── lane/
│       └── main.go                 # 单文件入口：flag/env 解析、slog 初始化、装配 db + web.DistFS -> server、优雅停机并 Close DB
├── internal/
│   ├── db/
│   │   ├── db.go                   # 单一连接串自动识别 SQLite/Postgres、SQLite _pragma 与单连接、Goose 迁移执行、返回 *bun.DB
│   │   └── db_test.go              # :memory: SQLite 校验 PRAGMA、fstest.MapFS 驱动 Goose 迁移与事务提交/回滚
│   └── server/                     # 纯 HTTP 引擎底座（零 feature/* 导入，仅 2 个实现文件）
│       ├── server.go               # Echo v5 实例、BodyLimit/ReadHeaderTimeout 边界保护、JSON 错误处理、/healthz & /readyz & /api/v1/info
│       ├── spa.go                  # 基于注入的 fs.FS 统一用 c.FileFS 实现 GET/HEAD 静态缓存分级与 SPA 回退
│       └── server_test.go          # httptest + fstest.MapFS 验证 API 404 / 静态 404 / GET & HEAD / /index.html 无 301 / SPA 回退
└── web/                            # 前端工程根目录（由 pnpm 管理，含原地嵌入桥接文件）
    ├── embed_prod.go               # //go:build embed  (//go:embed all:dist，返回 fs.FS)
    ├── embed_dev.go                # //go:build !embed (返回 nil)
    ├── package.json
    ├── components.json             # shadcn 配置 (base: "base", Tailwind v4)
    ├── index.html
    ├── tsconfig.json
    ├── tsconfig.app.json
    ├── vite.config.ts              # Vite 8 + React + Tailwind v4 + /api 同源代理
    └── src/
        ├── main.tsx
        ├── index.css               # @import "tailwindcss" 与 shadcn Base UI 主题变量
        ├── router.tsx              # React Router v7 (createBrowserRouter) 最小路由表
        ├── routes/                 # 薄 URL 路由地图层
        │   ├── index.tsx           # 首页 (/)：请求 /api/v1/info 展示前后端与数据库联调状态
        │   └── not-found.tsx       # 404 页 (*)
        ├── components/ui/button.tsx
        └── lib/utils.ts
```

---

## 三、P0 核心实现样板

### 3.1 单文件启动与装配入口（`cmd/lane/main.go`）

```go
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/server"
	"github.com/hstarorg/lane/web"
)

var version = "dev"

type Config struct {
	Addr string
	Env  string // "dev" | "prod"
	DB   string // postgres://... or SQLite path
}

func LoadConfig(args []string) (Config, error) {
	fs := flag.NewFlagSet("lane", flag.ContinueOnError)
	var cfg Config
	fs.StringVar(&cfg.Addr, "addr", envOr("LANE_ADDR", ":8080"), "HTTP listen address")
	fs.StringVar(&cfg.Env, "env", envOr("LANE_ENV", "dev"), "Environment (dev|prod)")
	fs.StringVar(&cfg.DB, "db", envOr("LANE_DB", "data/lane.db"), "PostgreSQL URL (postgres://...) or SQLite file path")
	return cfg, fs.Parse(args)
}

func main() {
	cfg, err := LoadConfig(os.Args[1:])
	if err != nil {
		os.Exit(2)
	}

	var handler slog.Handler = slog.NewTextHandler(os.Stdout, nil)
	if cfg.Env == "prod" {
		handler = slog.NewJSONHandler(os.Stdout, nil)
	}
	slog.SetDefault(slog.New(handler))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.DB)
	if err != nil {
		slog.Error("open database", "err", err)
		os.Exit(1)
	}
	// Flush SQLite WAL checkpoint after HTTP server finishes draining.
	defer func() { _ = database.Close() }()

	srv := server.New(database, web.DistFS(), buildVersion())
	if err := server.Start(ctx, srv, cfg.Addr); err != nil {
		slog.Error("server exited", "err", err)
		os.Exit(1)
	}
}

func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.revision" && len(s.Value) >= 7 {
				return "dev-" + s.Value[:7]
			}
		}
	}
	return version
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

### 3.2 数据库连接与迁移底座（`internal/db/db.go`）

```go
package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	_ "modernc.org/sqlite"
)

func Open(ctx context.Context, dsn string) (*bun.DB, error) {
	// shortcut: passes nil migrationsFS while P0 has zero tables, embed migrations/{sqlite,postgres}/*.sql when 00001 lands
	return openDB(ctx, dsn, nil)
}

func openDB(ctx context.Context, dsn string, migrations fs.FS) (*bun.DB, error) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		return openPostgres(ctx, dsn, migrations)
	}
	return openSQLite(ctx, dsn, migrations)
}

func openSQLite(ctx context.Context, rawDSN string, migrations fs.FS) (*bun.DB, error) {
	if rawDSN != ":memory:" && !strings.Contains(rawDSN, "mode=memory") {
		cleanPath := strings.TrimPrefix(strings.SplitN(rawDSN, "?", 2)[0], "file:")
		if dir := filepath.Dir(cleanPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o750); err != nil {
				return nil, fmt.Errorf("create sqlite dir: %w", err)
			}
		}
	}

	sep := "?"
	if strings.Contains(rawDSN, "?") {
		sep = "&"
	}
	dsn := rawDSN + sep + "_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"

	sqldb, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// shortcut: single SQLite conn serializes concurrent reads with writes, split read/write pools when read latency blocks under load
	sqldb.SetMaxOpenConns(1)

	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if err := runMigrations(ctx, sqldb, "sqlite3", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return bun.NewDB(sqldb, sqlitedialect.New()), nil
}

func openPostgres(ctx context.Context, dsn string, migrations fs.FS) (*bun.DB, error) {
	sqldb, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}
	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	if err := runMigrations(ctx, sqldb, "postgres", migrations); err != nil {
		_ = sqldb.Close()
		return nil, err
	}
	return bun.NewDB(sqldb, pgdialect.New()), nil
}

func runMigrations(ctx context.Context, sqldb *sql.DB, gooseDialect string, fsys fs.FS) error {
	if fsys == nil {
		return nil
	}
	matches, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return fmt.Errorf("glob migrations (%s): %w", gooseDialect, err)
	}
	if len(matches) == 0 {
		return nil
	}
	provider, err := goose.NewProvider(goose.Dialect(gooseDialect), sqldb, fsys)
	if err != nil {
		return fmt.Errorf("init goose provider (%s): %w", gooseDialect, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("run %s migrations: %w", gooseDialect, err)
	}
	return nil
}
```

### 3.3 纯 HTTP 引擎与信任边界保护（`internal/server/server.go`）

```go
package server

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/uptrace/bun"
)

func New(database *bun.DB, uiFS fs.FS, version string) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = jsonErrorHandler

	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	e.Use(middleware.BodyLimit(4 << 20)) // 4 MiB default trust-boundary limit

	e.GET("/healthz", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})
	e.GET("/readyz", func(c *echo.Context) error {
		if err := database.PingContext(c.Request().Context()); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	api := e.Group("/api/v1")
	api.GET("/info", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{
			"name":    "lane",
			"version": version,
		})
	})

	registerSPA(e, uiFS)
	return e
}

func Start(ctx context.Context, e *echo.Echo, addr string) error {
	sc := echo.StartConfig{
		Address:         addr,
		GracefulTimeout: 10 * time.Second,
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			// Do not set a short global WriteTimeout: it would kill long-lived SSE/WebSocket streams.
			return nil
		},
	}
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func jsonErrorHandler(c *echo.Context, err error) {
	if resp, uErr := echo.UnwrapResponse(c.Response()); uErr == nil && resp.Committed {
		return
	}
	code := http.StatusInternalServerError
	msg := http.StatusText(code)

	var sc echo.HTTPStatusCoder
	if errors.As(err, &sc) {
		code = sc.StatusCode()
		msg = err.Error()
	} else {
		slog.Error("unhandled request error", "path", c.Request().URL.Path, "err", err)
	}

	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(code)
		return
	}
	_ = c.JSON(code, map[string]string{"message": msg})
}
```

### 3.4 原地零拷贝嵌入与显式注入式 SPA 托管（`web/embed_*.go` & `internal/server/spa.go`）

`web/embed_prod.go`：
```go
//go:build embed

package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var distEmbedFS embed.FS

func DistFS() fs.FS {
	sub, _ := fs.Sub(distEmbedFS, "dist")
	return sub
}
```

`web/embed_dev.go`：
```go
//go:build !embed

package web

import "io/fs"

func DistFS() fs.FS { return nil }
```

`internal/server/spa.go`（统一使用 `c.FileFS` 消除 `/index.html` `301` 重定向怪癖，同时覆盖 `GET` 与 `HEAD`）：
```go
package server

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

func registerSPA(e *echo.Echo, uiFS fs.FS) {
	if uiFS == nil {
		devRoot := func(c *echo.Context) error {
			return c.JSON(http.StatusOK, map[string]string{
				"message": "Lane API dev server running. Visit http://localhost:5173 for web UI.",
			})
		}
		e.GET("/", devRoot)
		e.HEAD("/", devRoot)
		return
	}

	handleSPA := func(c *echo.Context) error {
		reqPath := strings.TrimPrefix(path.Clean("/"+c.Request().URL.Path), "/")

		if reqPath == "api" || strings.HasPrefix(reqPath, "api/") || reqPath == "healthz" || reqPath == "readyz" {
			return echo.ErrNotFound
		}

		if reqPath != "" && reqPath != "index.html" {
			if info, err := fs.Stat(uiFS, reqPath); err == nil && !info.IsDir() {
				if strings.HasPrefix(reqPath, "assets/") {
					c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				return c.FileFS(reqPath, uiFS)
			}
			if strings.HasPrefix(reqPath, "assets/") {
				return echo.ErrNotFound
			}
		}

		c.Response().Header().Set("Cache-Control", "no-cache")
		return c.FileFS("index.html", uiFS)
	}

	e.GET("/*", handleSPA)
	e.HEAD("/*", handleSPA)
}
```

### 3.5 统一编排 `Makefile`（兼容 GNU Make 3.81，保留编译缓存与可重现构建）

```makefile
APP_NAME := lane
BIN_DIR  := bin
WEB_DIR  := web

VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS  := -s -w -X 'main.version=$(VERSION)'

.DEFAULT_GOAL := help

.PHONY: help deps dev dev-server dev-web build build-web build-server build-linux test lint clean

help: ## 显示所有可用 Make 命令
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

deps: ## 安装前后端全部依赖 (go mod tidy + pnpm install)
	go mod tidy
	pnpm --dir $(WEB_DIR) install

dev-server: ## 单独启动后端开发服务 (:8080；本机有 air 则热重载，否则编译直跑防孤儿进程)
	@# shortcut: runs a static Go binary without live-reload when air is absent, install air or restart make dev after .go edits
	@if command -v air >/dev/null 2>&1; then \
		exec air; \
	else \
		mkdir -p tmp && go build -o tmp/$(APP_NAME)-dev ./cmd/$(APP_NAME) && exec ./tmp/$(APP_NAME)-dev -addr :8080; \
	fi

dev-web: ## 单独启动前端 Vite 8 HMR 开发服务器 (:5173)
	pnpm --dir $(WEB_DIR) dev

dev: ## 并行启动前后端开发环境 (Ctrl+C 信号直达子进程，不残留端口占用)
	@# shortcut: runs a static Go binary without live-reload when air is absent, install air or restart make dev after .go edits
	@trap 'trap - INT TERM EXIT; kill $$SERVER_PID $$WEB_PID 2>/dev/null || true; wait 2>/dev/null || true' INT TERM EXIT; \
	if command -v air >/dev/null 2>&1; then \
		air & SERVER_PID=$$!; \
	else \
		mkdir -p tmp && go build -o tmp/$(APP_NAME)-dev ./cmd/$(APP_NAME) || exit 1; \
		./tmp/$(APP_NAME)-dev -addr :8080 & SERVER_PID=$$!; \
	fi; \
	pnpm --dir $(WEB_DIR) dev & WEB_PID=$$!; \
	wait

build-web: ## 构建前端生产静态资源至 web/dist
	pnpm --dir $(WEB_DIR) build

build-server: ## 编译嵌入前端资源的 Go 单二进制 (需先执行 build-web)
	@test -f $(WEB_DIR)/dist/index.html || (echo "Error: $(WEB_DIR)/dist/index.html missing; run 'make build-web' first" && exit 1)
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 go build -tags embed -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP_NAME) ./cmd/$(APP_NAME)

build: ## 完整构建前后端一体化单二进制产物 (bin/lane)
	$(MAKE) build-web
	$(MAKE) build-server
	@echo "Built single binary: $(BIN_DIR)/$(APP_NAME)"

build-linux: ## 交叉编译 Linux 单二进制产物 (amd64 & arm64)
	$(MAKE) build-web
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -tags embed -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP_NAME)-linux-amd64 ./cmd/$(APP_NAME)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -tags embed -trimpath -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/$(APP_NAME)-linux-arm64 ./cmd/$(APP_NAME)

test: ## 运行后端竞态单测与前端 TypeScript 类型检查
	go test -race ./...
	pnpm --dir $(WEB_DIR) run typecheck

lint: ## 运行前后端静态检查
	go vet ./...
	pnpm --dir $(WEB_DIR) run lint

clean: ## 清理所有构建临时产物
	rm -rf $(BIN_DIR) $(WEB_DIR)/dist tmp
```

---

## 四、最小有效测试与落地验收步骤

### 4.1 必含的两组核心测试
1. **`internal/server/server_test.go`（直接注入 `fstest.MapFS` + `httptest`）**：
   - `GET /api/v1/info` -> `200` JSON；`GET /readyz` -> 真实 `:memory:` `db.PingContext` 返回 `200`；
   - `GET /api/v1/unknown` 与 `HEAD /api/v1/unknown` -> `404`（不被 SPA 回退吞掉，`HEAD` 无响应体）；
   - `GET /assets/app.js` 与 `HEAD /assets/app.js` -> `200` + `Cache-Control: public, max-age=31536000, immutable`；
   - `GET /assets/missing.js` -> `404`（不含 `immutable` 头、不返回 `index.html`）；
   - `GET /index.html` 与 `GET /environments` -> `200` `index.html` + `Cache-Control: no-cache`（无 `301` 重定向）。
2. **`internal/db/db_test.go`**：
   - `:memory:` SQLite 调用 `openDB(ctx, ":memory:", fstest.MapFS{"00001_test.sql": ...})`，验证 PRAGMA 生效、`goose.NewProvider` 迁移成功执行，以及 `RunInTx` 事务提交与回滚。

### 4.2 落地执行顺序
1. **后端底座**：`go mod init github.com/hstarorg/lane` -> `go mod edit -ignore=./web/node_modules` -> 拉取 P0 依赖 -> 实现 `cmd/lane/main.go`、`internal/{db,server}`、`web/embed_{prod,dev}.go` 及单测。
2. **前端底座（`web/`）**：`pnpm` 初始化 Vite 8 + React 19 + TS -> 配置 `@tailwindcss/vite`、路径别名 `@/*` 与 `/api` 代理 -> `pnpm --dir web dlx shadcn@latest init -t vite -b base` 初始化 Base UI 与 `button` -> 接入 `react-router` 实现最小联调页（`src/routes/index.tsx`）。
3. **构建与验收**：落地 `Makefile` 与 `.gitignore` -> 验证无 `web/dist` 时 `go test -race ./...` 通过 -> 验证 `make lint && make test && make build` 产出 `bin/lane` 并实测全部路由边界。

---

## 五、待实机验证项与长期风险

1. **【待实机验证】Echo v5 具体小版本签名**：`middleware.RequestLogger()`、`middleware.BodyLimit(4 << 20)`、`echo.StartConfig.BeforeServeFunc`、`c.FileFS`、`echo.HTTPStatusCoder` 及 `echo.UnwrapResponse(c.Response()).Committed` 需在 `go get github.com/labstack/echo/v5@latest` 后通过实机编译与 `httptest` 确认。
2. **【待实机验证】pnpm `12.26.0` + Node `v26.14.0` 原生包安装**：实测 Vite 8（Rolldown）与 Tailwind v4（Oxide）在 `pnpm install && pnpm build` 下是否需要配置 `pnpm.onlyBuiltDependencies`。
3. **【配置约束】单一 `-db` 连接串格式**：合并驱动配置后，PostgreSQL 连接串须统一使用 `postgres://` 或 `postgresql://` URL 格式（不支持旧式 `host=... dbname=...` 键值对格式）。
4. **【长期风险】双库 SQL 迁移漂移与 SQLite 单写者边界**：引入首张真实业务表后须在 CI 同时运行内存 SQLite 与 Postgres 容器集成测试防 Schema 漂移；后续部署实时日志须走内存 RingBuffer / 本地文件，避免逐行高频写 SQLite 引发写锁排队。
