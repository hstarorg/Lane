# 快速开始

Lane 将后端服务、前端界面与远程 Agent 全部打包在同一个多架构容器镜像（`ghcr.io/hstarorg/lane:latest`，支持 `linux/amd64` 与 `linux/arm64`）中。

## 1. 启动服务端

### 使用 `docker run`（默认 SQLite）

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

### 使用 `compose.yaml`

```yaml
services:
  lane:
    image: ghcr.io/hstarorg/lane:latest
    restart: unless-stopped
    ports:
      - "8080:80"
    volumes:
      - /var/lib/lane:/var/lib/lane
      - /var/run/docker.sock:/var/run/docker.sock
```

### 使用外部 PostgreSQL

如果希望使用 PostgreSQL 替代 SQLite，通过 `LANE_DB` 传入连接串，并**必须显式设置 `LANE_SECRET_KEY`**（可用 `openssl rand -hex 32` 生成）：

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -e LANE_DB='postgres://user:pass@pg-host:5432/lane?sslmode=disable' \
  -e LANE_SECRET_KEY='<32-byte-hex-secret>' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

::: warning PostgreSQL 模式必须配置 `LANE_SECRET_KEY`
SQLite 模式下加密主密钥会自动保存在数据目录的 `.lane.key` 中。使用外部 PostgreSQL 时通常不会挂载 `/var/lib/lane`，因此 Lane 强制要求通过 `LANE_SECRET_KEY` 传入主密钥，避免容器重建后密钥丢失导致仓库凭据、项目 Secrets 和 Agent Token 无法解密。
:::

## 2. 初始化主人账号

浏览器访问 `http://localhost:8080`，系统会自动跳转到 `/setup` 完成唯一主人账号创建。初始化完成后 `/setup` 路由将永久锁定。

## 3. 内置本地目标

服务端启动时会自动探测本机运行时：

- **本地 Docker（`local-docker`）**：挂载了 `/var/run/docker.sock` 且存在 `docker compose` 时自动启用。
- **本地集群（`local-k8s`）**：当 Lane 本身运行在 Kubernetes 集群内且具备 ServiceAccount 时自动启用，无需额外部署 Agent。

## 4. 创建并部署第一个项目

1. 在左侧点击 **New project**，选择 **Docker Compose** 或 **Kubernetes**，并指定交付目标（也可先留空，稍后再分配）。
2. 在编辑器中编写标准 `compose.yaml` 或多文档 `manifest.yaml`，右侧配置 `.env`（Kubernetes 项目同时提供加密 Secrets 面板）。
3. 点击 **Save & Deploy**，在弹出的 **Deployments & history** 面板中实时观察 5 步部署进度（Preflight → Prepare → Pull → Apply → Verify）。
4. 部署完成后即可在工作区直接查看容器/Pod 运行态、实时日志流、执行 Start / Restart / Stop / Down，或点击容器旁的终端按钮打开交互式 Bash。

::: tip 历史快照说明
点击历史记录中的 **Restore to editor** 会将该次发布的 `manifest`、`k8s_namespace` 和 `.env` 快照回填到编辑器，供你确认后再次部署。历史快照不包含 Secrets 明文，重新部署时沿用项目当前最新密钥。
:::
