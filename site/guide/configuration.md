# 环境变量与配置

Lane 支持通过环境变量或命令行参数进行配置，命令行参数优先级高于环境变量。

## 服务端配置

| 环境变量 | 命令行参数 | 默认值（Docker / 二进制） | 说明 |
| :--- | :--- | :--- | :--- |
| `LANE_ADDR` | `-addr` | `:80` / `:8080` | HTTP 监听地址 |
| `LANE_DB` | `-db` | `/var/lib/lane/lane.db` / `data/lane.db` | SQLite 文件路径或 `postgres://...` 连接串 |
| `LANE_SECRET_KEY` | — | SQLite 自动生成 / **Postgres 必填** | 加密主密钥；使用 PostgreSQL 时必须显式配置（推荐 `openssl rand -hex 32`） |
| `LANE_ENV` | `-env` | `prod` / `dev` | 运行模式：`prod` 输出 JSON 结构化日志，`dev` 输出可读文本日志 |
| `LANE_LOG_LEVEL` | `-log-level` | `info` | 日志级别：`debug` / `info` / `warn` / `error` |

## 远程 Agent 配置（`-agent` 模式）

| 环境变量 | 命令行参数 | 说明 |
| :--- | :--- | :--- |
| `LANE_AGENT` | `-agent` | 设为 `true` 或传 `-agent` 以远程执行 Agent 模式启动 |
| — | `-check` | 搭配 `-agent` 使用，执行单次连通性与运行时自检后退出 |
| `LANE_AGENT_TOKEN` | `-token` | 自包含 Agent Token（内含服务端地址与密钥） |
| `LANE_AGENT_SERVER` | `-server` | 可选，**覆盖 Token 内嵌的服务端 URL**（无需重置 Token） |
| `LANE_AGENT_WORK_DIR` | `-work-dir` | 可选，Agent 存放 Compose 项目文件的工作目录 |
| `LANE_AGENT_HOSTNAME` | `-hostname` | 可选，自定义上报到控制面的主机/节点名称 |
| `LANE_AGENT_CA_CERT` | `-ca-cert` | 可选，自签 HTTPS 场景下用于校验服务端的 PEM CA 证书路径 |
| `LANE_AGENT_INSECURE` | `-insecure-skip-verify` | 设为 `true` 时跳过服务端 TLS 证书校验（仅限内网自签场景） |

## 常用运维命令

查看版本号：

```sh
lane -version
```

健康检查端点（免鉴权）：

- `GET /healthz`：进程存活检查，返回 `200 {"status":"ok"}`。
- `GET /readyz`：数据库连通性检查，正常返回 `200 {"status":"ready"}`，数据库不可用时返回 `503`。
