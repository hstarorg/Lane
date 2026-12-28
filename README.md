# Lane

**中文** | [English](./README.en.md) | [官网与文档](https://lane.hstar.org)

面向个人开发者的轻量级自托管应用部署平台，统一管理 **Docker Compose** 与 **Kubernetes**。

服务端与远程 Agent 共享同一个单二进制产物与容器镜像（`ghcr.io/hstarorg/lane`）。

## 特性

- **Docker Compose 与 Kubernetes 原生编排**：单份 `compose.yaml` 或多文档 `manifest.yaml` + `.env` 驱动，支持 Kubernetes 加密机密（Secrets）与历史配置快照恢复到编辑器（部署时沿用当前项目机密）。
- **免开端口反向 Agent**：跨机节点通过纯 HTTP/HTTPS 长轮询主动连回服务端，无需配置反代 WebSocket 或开放目标机入站端口；本机挂载 `docker.sock` 或运行于 K8s 集群内时自动内置本地目标。
- **单人极简安全**：单一主人账号、数据库会话实时可视与一键踢下线，内置私有镜像仓库加密凭据管理。
- **实时观测**：容器/Pod 状态自动校准、实时日志流、一键启停重启与部署进度追踪。

## 界面预览

![首页概览](./docs/images/overview.png)

<details>
<summary>更多界面截图（Targets / Edit / Deploy / Bash）</summary>

| 部署目标管理（Targets） | 项目编辑（Edit） |
| :---: | :---: |
| ![部署目标管理](./docs/images/targets.png) | ![项目编辑](./docs/images/edit.png) |

| 部署进度与历史（Deploy） | 容器终端（Bash） |
| :---: | :---: |
| ![部署进度与历史](./docs/images/deploy.png) | ![容器终端](./docs/images/bash.png) |

</details>

## 快速开始

### 1. 启动服务端

使用 `docker run`：

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

或使用 `compose.yaml`：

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

打开 `http://localhost:8080` 完成初始化设置。
- 挂载 `/var/run/docker.sock` 会自动启用内置本地 Docker 目标（`local-docker`）。
- 若服务端本身部署在 Kubernetes 集群内且具备 ServiceAccount，会自动启用内置本地集群目标（`local-k8s`），无需额外部署 Agent。
- 若通过 Nginx 等反向代理暴露服务端，请务必透传原始 `Host` 头（如 `proxy_set_header Host $http_host;`），否则写接口同源 CSRF 校验会返回 `403`。

### 2. 接入远程 Agent

在 **Targets** 页面新建目标节点获取 Token（页面会直接生成对应命令，也可在部署前通过 `-agent -check` 做一次连通性与运行时自检）。

#### 远程 Docker 主机

```sh
docker run -d \
  --name lane-agent \
  --restart unless-stopped \
  -e LANE_AGENT_TOKEN='<TOKEN>' \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest \
  -agent
```

#### 远程 Kubernetes 集群

在目标集群执行以下清单（或直接从 **Targets → Install cmd** 复制已填好 Token 的版本）：

```sh
kubectl apply -f - <<'EOF'
apiVersion: v1
kind: ServiceAccount
metadata:
  name: lane-agent
  namespace: kube-system
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: lane-agent-admin
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cluster-admin
subjects:
  - kind: ServiceAccount
    name: lane-agent
    namespace: kube-system
---
apiVersion: v1
kind: Secret
metadata:
  name: lane-agent-token
  namespace: kube-system
type: Opaque
stringData:
  token: "<TOKEN>"
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: lane-agent
  namespace: kube-system
spec:
  replicas: 1
  strategy:
    type: Recreate
  selector:
    matchLabels:
      app: lane-agent
  template:
    metadata:
      labels:
        app: lane-agent
    spec:
      serviceAccountName: lane-agent
      containers:
        - name: agent
          image: ghcr.io/hstarorg/lane:latest
          args: ["-agent"]
          env:
            - name: LANE_AGENT_TOKEN
              valueFrom:
                secretKeyRef:
                  name: lane-agent-token
                  key: token
            - name: LANE_AGENT_HOSTNAME
              valueFrom:
                fieldRef:
                  fieldPath: spec.nodeName
EOF
```

说明：
- Deployment 固定使用 `replicas: 1` 与 `strategy.type: Recreate`，防止滚动升级期间新旧 Pod 同时持有同一 Token 冲突。
- 默认通过 `ClusterRoleBinding` 授予 `cluster-admin` 以支持跨命名空间部署、清理和日志读取；如需收敛权限，可替换为限定命名空间的 `RoleBinding`。

### 3. 私有镜像仓库

推荐直接在 **Settings → Registries** 中添加私有仓库凭据（支持连接测试、全局加密存储，部署时自动注入本地与远程 Agent）。

<details>
<summary>备选：复用宿主机 Docker 登录凭据（~/.docker/config.json）</summary>

Docker 认证信息保存在 `~/.docker/config.json` 中（不在 `docker.sock` 里）：

- **Linux 宿主机**（执行 `docker login` 后）：挂载 `-v ~/.docker/config.json:/root/.docker/config.json:ro`。
- **Docker Desktop / 系统钥匙串 `credsStore`**（macOS 等）：凭据保存在系统钥匙串中无法直接挂载，可先生成容器可读的配置目录：

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

随后启动 Lane 时加上 `-v /var/lib/lane/.docker:/root/.docker:ro` 即可。

</details>

## 环境变量

### 服务端

| 变量 | 默认值（Docker） | 说明 |
| :--- | :--- | :--- |
| `LANE_ADDR` | `:80` | HTTP 监听地址（非 Docker 环境默认 `:8080`） |
| `LANE_DB` | `/var/lib/lane/lane.db` | SQLite 文件路径或 `postgres://...` 连接串 |
| `LANE_SECRET_KEY` | SQLite 自动生成 / **Postgres 必填** | 项目机密、Agent Token 与仓库凭据的加密主密钥；SQLite 自动持久化在数据目录 `.lane.key`，使用 `postgres://...` 时必须显式配置（可用 `openssl rand -hex 32` 生成），避免容器重建后密钥丢失导致无法解密 |
| `LANE_ENV` | `prod` | 运行环境（`prod` 输出 JSON 日志，非 Docker 默认 `dev` 文本日志） |
| `LANE_LOG_LEVEL` | `info` | 日志级别（`debug` / `info` / `warn` / `error`） |

### Agent（`-agent` 模式）

| 变量 | 对应参数 | 说明 |
| :--- | :--- | :--- |
| `LANE_AGENT_TOKEN` | `-token` | 自包含 Agent Token（内含服务端地址与密钥） |
| `LANE_AGENT_SERVER` | `-server` | 可选，**覆盖 Token 内嵌的 Server 地址**（例如 Token 在 `localhost` 生成需改连局域网 IP / 域名 / K8s 内网 Service，无需重置 Token） |
| `LANE_AGENT_WORK_DIR` | `-work-dir` | 可选，Agent 存放项目 Compose 文件的工作目录 |
| `LANE_AGENT_HOSTNAME` | `-hostname` | 可选，自定义上报的主机/节点名（K8s 清单通过 `spec.nodeName` 自动注入） |
| `LANE_AGENT_CA_CERT` | `-ca-cert` | 可选，自签 HTTPS 场景下用于校验服务端的 PEM CA 证书路径 |
| `LANE_AGENT_INSECURE` | `-insecure-skip-verify` | 设为 `true` 时跳过服务端 TLS 证书校验（仅建议内网自签场景） |

## 本地开发

```sh
make deps   # 安装 Go 与前端依赖
make dev    # 启动后端 (:8080) + Vite HMR (:5173)
make test   # 运行后端竞态测试与前端类型检查
make build  # 构建前后端一体化单二进制 (bin/lane)
```

## 许可协议

[MITNC-1.1](./LICENSE)（Source-Available / Anti-Capture）
