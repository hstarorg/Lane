# 私有镜像仓库

公有镜像以及宿主机已登录的 Docker 凭据默认直接可用。如果需要拉取私有镜像，推荐在 Lane 中集中管理仓库凭据。

## 1. 在界面中添加凭据（推荐）

进入 **Settings → Registries → Add registry**：

1. 选择预设（Docker Hub / GHCR / Quay / GitLab）或填入自建 OCI v2 仓库域名（如 `registry.internal:5000`）。
2. 填写用户名与访问令牌/密码；如果目标是内网 HTTP 或自签 HTTPS 仓库，勾选 **Allow insecure HTTP / self-signed TLS**。
3. 点击 **Test** 实时验证 OCI v2 连通性与凭据（同时支持 Basic 与 Bearer Token 挑战鉴权），确认通过后保存。

所有仓库密码均使用服务端主密钥进行 AES-GCM 静态加密存储，列表与编辑接口永不回传明文，发布日志与报错信息中会自动脱敏。

## 2. 部署时的自动注入机制

- **Docker Compose 目标（本机与远程 Agent）**：在 `pull` 与 `apply` 阶段，Lane 会在临时目录生成权限为 `0700/0600` 的 `DOCKER_CONFIG/config.json`，与宿主机已有认证合并（同域名下 Lane 配置优先），同时自动保留宿主机 `cli-plugins` 与可达的 Docker Context；步骤结束后立即清理临时目录。
- **Kubernetes 目标**：在 `apply` 阶段，Lane 自动在项目命名空间内同步名为 `lane-registry-auth` 的 `kubernetes.io/dockerconfigjson` Secret，并自动追加到工作负载的 `imagePullSecrets` 中（保留你原本声明的其他拉取密钥）。

## 3. 备选：直接挂载宿主机 `~/.docker/config.json`

如果你更习惯使用宿主机本机 `docker login` 凭据，而非在 Lane 中维护：

- **Linux 宿主机**：在启动 Lane 或 `lane-agent` 容器时加上 `-v ~/.docker/config.json:/root/.docker/config.json:ro`。
- **macOS / Windows Docker Desktop**：系统默认使用钥匙串 `credsStore`，无法直接挂载到 Linux 容器内，可先生成一份容器可读的配置目录：

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

随后启动容器时挂载 `-v /var/lib/lane/.docker:/root/.docker:ro` 即可。
