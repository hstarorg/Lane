APP_NAME := lane
BIN_DIR  := bin
WEB_DIR  := web

VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS  := -s -w -X 'main.version=$(VERSION)'

.DEFAULT_GOAL := help

.PHONY: help deps dev dev-server dev-web dev-agent site-dev site-build build build-web build-server build-linux test test-e2e lint clean

help: ## 显示所有可用 Make 命令
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*?##/ { printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

deps: ## 安装前后端与测试全部依赖 (go mod tidy + pnpm install)
	go mod tidy
	pnpm --dir $(WEB_DIR) install
	pnpm --dir tests/e2e install

dev-server: ## 单独启动后端开发服务 (:8080；本机有 air 则热重载，否则编译直跑防孤儿进程)
	@# shortcut: runs a static Go binary without live-reload when air is absent, install air or restart make dev after .go edits
	@if command -v air >/dev/null 2>&1; then \
		exec air; \
	else \
		mkdir -p tmp && go build -o tmp/$(APP_NAME)-dev ./cmd/$(APP_NAME) && exec ./tmp/$(APP_NAME)-dev -addr :8080; \
	fi

dev-web: ## 单独启动前端 Vite 8 HMR 开发服务器 (:5173)
	pnpm --dir $(WEB_DIR) dev

site-dev: ## 启动 VitePress 官网与文档站本地预览
	pnpm --dir site dev

site-build: ## 构建 VitePress 官网静态产物至 site/.vitepress/dist
	pnpm --dir site build

dev-agent: ## 本地免发版启动远端 Agent 联调 (用法: make dev-agent TOKEN=<token>)
	@test -n "$(TOKEN)" || (echo "Error: TOKEN is required (usage: make dev-agent TOKEN=<token>)" && exit 1)
	@mkdir -p tmp/agent-projects
	go run ./cmd/$(APP_NAME) -agent -token "$(TOKEN)" -work-dir tmp/agent-projects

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

test-e2e: build ## 编译单二进制并运行全栈 Playwright E2E 测试
	pnpm --dir tests/e2e test

lint: ## 运行前后端静态检查
	go vet ./...
	pnpm --dir $(WEB_DIR) run lint

clean: ## 清理所有构建临时产物
	rm -rf $(BIN_DIR) $(WEB_DIR)/dist tmp
