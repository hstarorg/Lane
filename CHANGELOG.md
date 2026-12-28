# 更新日志（Changelog）

本文件记录 Lane 每个版本的主要变更。版本发布对应 `ghcr.io/hstarorg/lane:<version>` 镜像与 `v<version>` Git 标签。

## [v0.1.0] - 2026-12-28

### 新增
- **多语言支持（i18n）**：接入 `i18next` + `react-i18next`，内置英文（`en`）与简体中文（`zh-CN`）静态语言包、顶栏语言切换器、`<html lang>` 自动同步及本地偏好持久化，覆盖登录、设置、目标节点、镜像仓库与项目全流程页面。
- **发版自动打 Git Tag**：`Publish Docker Image` 工作流新增版本号格式与重复标签校验，镜像推送成功后自动创建并推送 `v<version>` 附注标签。

### 优化与变更
- **统一 Kubernetes 环境变量存储**：将 Kubernetes 项目的环境变量统一收敛为单个托管 Secret（`Secret/<project>-env`），部署时自动清理历史 ConfigMap，并简化前端编辑区移除冗余的独立 Secrets 面板。
- **界面视觉与编辑体验升级**：重构工作区卡片层级与边框风格，统一项目编辑页（`compose.yaml` + `.env` 表单/文本双模式）样式，清理登录页冗余提示与版本信息。
- **文档完善**：在 [README.md](./README.md) 与 [README.en.md](./README.en.md) 中新增首页、Targets、Edit、Deploy、Bash 界面预览截图，并补充 Kubernetes Agent 清单、Compose 快速启动及完整环境变量说明。

### 修复
- 消除切换项目时工作区顶部操作栏的抖动问题，修复首页最近部署记录对齐问题。
- 项目列表改为按 `created_at DESC` 排序，避免编辑项目后侧边栏顺序跳动。
- 修复私有镜像仓库认证使用临时 `DOCKER_CONFIG` 时丢失 Docker `cli-plugins` 与可用上下文的问题。

## [v0.0.3] - 2026-12-28

### 新增
- **容器交互式终端（Bash）**：支持在项目工作区一键打开容器/Pod 交互式 PTY 终端（基于 WebSocket + xterm.js），同时兼容本地/远程 Docker Compose 与 Kubernetes 目标。
- **在线会话详情增强**：记录并展示当前登录会话的设备、浏览器、IP、归属地与最后活跃时间。
- **异常状态校准**：支持识别并汇总 `unhealthy` 运行状态，统一目标节点在线状态标识。

### 优化与变更
- 容器/Pod 列表调整为日志区左侧带边框卡片布局，便于多服务切换查看。
- 缩短远程 Agent 的 HTTP 建连与 TLS 握手超时至 8 秒，加快断线重连速度。
- 将中文文档设为默认 `README.md`，英文版迁至 `README.en.md`。

### 修复
- 修复 Docker Compose 执行器中相对路径 `workDir` 解析及 `compose config` 文件名传参问题。
- 修复终端弹窗挂载时序导致的 xterm 挂载与聚焦问题，并将容器 exec 启动失败透传为可读的 WebSocket 错误信息。

### 测试
- 新增基于 Playwright 的全栈 E2E 测试套件（覆盖初始化、会话踢出、历史回滚、发布取消、远程 Agent 部署等核心流程）以及基于 `pglite` 的 PostgreSQL 集成测试。

## [v0.0.2] - 2026-12-28

### 新增
- **私有镜像仓库管理**：支持加密存储镜像仓库凭据、预设常用仓库模板、v2 认证连通性测试，以及按需开启非安全 HTTP / 自签名 TLS 选项。
- **工作区与编辑器升级**：项目页默认全宽展示实时运行日志（支持 ANSI 彩色输出、时间戳与日志级别高亮），按需切换编辑模式；YAML 编辑器接入 CodeMirror 语法高亮；部署输出独立为展开式 5 步时间线弹窗；支持基于快照对比自动标记 `Modified` 未应用变更。
- **目标节点与 Agent 增强**：支持查看安装命令、重置 Token、页面自动轮询与手动刷新；Agent 新增协议版本与能力协商、`-version`、`-agent -check` 运行时自检、自定义 CA/TLS 跳过校验、额外项目文件管理与清理（`.lane-files.json`）以及并发命令执行与优雅退出。
- **执行器加固**：Compose 执行器实现原子化配置写入、安全 `.env` 转义与就绪校验，并支持已停止项目的一键 `Start`；Kubernetes 执行器新增标签注入、配置哈希触发滚动更新、CronJob 恢复、幂等命名空间创建与无效资源清理。

### 安全
- 防止日志流 CLI 参数注入，并在子进程环境中剥离所有 `LANE_*` 控制面敏感变量。
- 使用 `os.OpenRoot` 约束项目文件写入目录并拒绝符号链接穿越。
- 拦截 Kubernetes `List`/`*List` 包装绕过并扩大集群级资源防护。
- 禁用 Agent 与仓库认证 HTTP 客户端的自动重定向；限制 Agent 轮询/事件载荷大小与数据库写入频率；修复空 `instance_id` 及轮询租约窗口期间的会话劫持风险。
- Docker 远程 Agent 启动命令改为通过 `LANE_AGENT_TOKEN` 环境变量传入凭据，避免出现在进程命令行参数中。

### 修复
- 修复项目运行操作路由至当前生效发布目标的问题，并将 `restarting`/`up` 容器状态正确归类为运行中。
- 稳定运行时状态栏高度并消除 SSE 日志流刷新闪烁。
- 要求 Kubernetes 探针存在有效 kubeconfig，并上报真实主机/节点名。

## [v0.0.1] - 2026-12-27

### 新增
- **单二进制与多架构镜像**：搭建 Go + React 单二进制内嵌架构（支持 SQLite / PostgreSQL），提供多架构 distroless Docker 镜像与 GHCR 手动发版工作流。
- **单人账号与会话安全**：实现首次初始化、登录/登出、Argon2id 密码哈希、Cookie 会话管理、在线会话列表、一键踢下线与密码修改。
- **目标节点与免开端口 Agent**：实现本机 `local-docker` / `local-k8s` 自动探测，以及基于纯 HTTP/HTTPS 长轮询的反向远程 Agent、能力校验与多实例冲突防护。
- **项目管理与 5 步部署引擎**：支持 Docker Compose 与 Kubernetes 项目创建、环境变量与 AES-256-GCM 加密机密管理、5 步发布流水线（预检、渲染校验、拉取镜像、应用变更、就绪验证）、SSE 实时日志流及历史快照回滚。
- **Dockge 风格控制台**：提供全屏项目与目标管理界面、容器子服务与可点击端口映射展示、实时日志查看以及浅色/深色主题切换。
