# 接入远程 Agent

Lane 的服务端与远程 Agent 使用同一份单二进制与容器镜像。远程节点通过纯出站 HTTP/HTTPS 长轮询主动连回服务端，**目标机不需要开放任何入站端口**，也不要求反向代理配置 WebSocket 转发。

## 1. 创建目标并获取 Token

在顶部进入 **Targets → Add target**：

1. 输入目标名称（如 `prod-tokyo`）并选择运行时类型（**Docker Compose** 或 **Kubernetes**）。
2. 确认内嵌的控制面地址（应确保目标机能访问该 HTTP 或 HTTPS 地址）。
3. 提交后页面会生成自包含 `LANE_AGENT_TOKEN` 与可直接复制的安装命令。后续随时可通过 **Install cmd** 回查，或通过 **Reset secret** 立即轮换密钥并踢断旧连接。

## 2. 接入远程 Docker 主机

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

Agent 上线后，Targets 页面会自动刷新为 **Online** 并展示节点主机名、平台架构、Docker/Compose 版本与工作目录。

## 3. 接入远程 Kubernetes 集群

在目标集群执行以下清单（推荐直接从 **Targets → Install cmd** 复制已填好 Token 的版本）：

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
- Deployment 固定使用 `replicas: 1` 与 `strategy.type: Recreate`，避免滚动升级期间新旧 Pod 持有同一 Token 产生并发冲突。
- 默认 `ClusterRoleBinding` 授予 `cluster-admin` 以支持跨命名空间部署、清理和日志读取；如需收敛权限，可替换为限定命名空间的 `RoleBinding`。

## 4. 上线前连通性自检（`-check`）

在正式拉起常驻 Agent 前，可以先做一次单次连通性与运行时能力自检，执行后立即退出且不留在线状态：

```sh
docker run --rm \
  -e LANE_AGENT_TOKEN='<TOKEN>' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest \
  -agent -check
```

## 5. 覆盖服务端地址与自签 HTTPS

- **覆盖地址**：如果 Token 在 `localhost` 下生成，但目标机需要通过局域网 IP、域名或 K8s Service 访问服务端，直接设置 `-e LANE_AGENT_SERVER='https://lane.example.com'`（或 `-server` 参数），无需重置 Token。
- **自签 HTTPS 证书**：挂载内网 CA 证书并通过 `-e LANE_AGENT_CA_CERT=/etc/ssl/certs/lane-ca.pem` 指定；仅在受控内网临时排查时可使用 `-e LANE_AGENT_INSECURE=true` 跳过证书校验。
