# Lane

**中文** | [English](./README.en.md)

面向 Docker Compose 与 Kubernetes 的轻量级自托管部署与发布平台。

服务端与远程 Agent 共享同一个单二进制产物与容器镜像（`ghcr.io/hstarorg/lane`）。

## 快速开始

### 启动服务端

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

打开 `http://localhost:8080` 完成初始化设置。挂载 `/var/run/docker.sock` 会自动启用内置的本地 Docker 目标节点。

### 接入远程 Agent

在 **Targets** 页面创建目标节点获取 Token（或直接从页面复制生成的 Docker / Kubernetes 部署命令）：

```sh
docker run -d \
  --name lane-agent \
  --restart unless-stopped \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest \
  -agent -token '<TOKEN>'
```

Kubernetes 集群可直接使用页面生成的 `kubectl apply` 清单（运行同一镜像，通过 `args: ["-agent"]` 和 `LANE_AGENT_TOKEN` 接入）。

### 私有镜像仓库

推荐直接在 **Settings → Registries** 中添加私有仓库凭据（支持连接测试、全局加密存储，部署时自动注入本地与远程 Agent）。

如需复用宿主机 Docker 凭据，Docker 认证信息位于 `~/.docker/config.json`（不在 `docker.sock` 中）：

- **Linux 宿主机**（执行 `docker login` 后）：挂载 `-v ~/.docker/config.json:/root/.docker/config.json:ro`。
- **Docker Desktop / 系统钥匙串 `credsStore`**（macOS 等）：凭据保存在宿主机钥匙串中无法直接挂载，可先生成容器可读的配置目录并挂载 `/var/lib/lane/.docker` 到 `/root/.docker`：

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

随后启动 Lane 时加上 `-v /var/lib/lane/.docker:/root/.docker:ro` 即可。

## 环境变量

| 变量 | 默认值（Docker） | 说明 |
| :--- | :--- | :--- |
| `LANE_ADDR` | `:80` | HTTP 监听地址（非 Docker 环境默认 `:8080`） |
| `LANE_DB` | `/var/lib/lane/lane.db` | SQLite 文件路径或 `postgres://...` 连接串 |
| `LANE_SECRET_KEY` | 自动生成 | 项目密钥与仓库凭据的可选加密主密钥 |
| `LANE_AGENT_TOKEN` | — | Agent 认证 Token（等同于 `-token` 参数） |
| `LANE_AGENT_SERVER` | — | 可选的控制面地址覆盖（等同于 `-server` 参数） |

## 本地开发

```sh
make deps   # 安装 Go 与前端依赖
make dev    # 启动后端 (:8080) + Vite HMR (:5173)
make build  # 构建前后端一体化单二进制 (bin/lane)
```
