# Lane

[中文](./README.md) | **English** | [Website & Docs](https://lane.hstar.org/en/)

Lightweight self-hosted deployment platform for **Docker Compose** and **Kubernetes**, built for solo developers.

Server and remote Agent share the same single binary and container image (`ghcr.io/hstarorg/lane`).

## Features

- **Native Docker Compose & Kubernetes**: Drive each project with a single `compose.yaml` or multi-doc `manifest.yaml` plus `.env`, with encrypted Kubernetes secrets and history snapshot restore to the editor (reusing current project secrets on redeploy).
- **Zero-Inbound-Port Reverse Agent**: Remote nodes connect out to the server over plain HTTP/HTTPS long-polling (no WebSocket reverse-proxy tweaks or inbound firewall holes). Local targets are auto-enabled when `docker.sock` is mounted or when running in-cluster.
- **Simple Single-Owner Security**: Single owner account, database-backed online sessions with instant revocation, and built-in encrypted private registry credentials.
- **Live Operations**: Reconciled container/pod status, live log streaming, instant start/restart/stop/down, and step-by-step deployment output.

## Screenshots

![Overview](./docs/images/overview.png)

<details>
<summary>More screenshots (Targets / Edit / Deploy / Bash)</summary>

| Targets | Project Editor |
| :---: | :---: |
| ![Targets](./docs/images/targets.png) | ![Project Editor](./docs/images/edit.png) |

| Deployments & History | Interactive Bash |
| :---: | :---: |
| ![Deployments & History](./docs/images/deploy.png) | ![Interactive Bash](./docs/images/bash.png) |

</details>

## Quick Start

### 1. Start the Server

With `docker run`:

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

Or with `compose.yaml`:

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

Open `http://localhost:8080` to complete initial setup.
- Mounting `/var/run/docker.sock` automatically registers the built-in local Docker target (`local-docker`).
- Running the server inside a Kubernetes cluster with a ServiceAccount automatically registers the built-in in-cluster target (`local-k8s`) with no separate agent needed.
- If serving Lane behind a reverse proxy (such as Nginx), preserve the original `Host` header (e.g. `proxy_set_header Host $http_host;`) so the built-in same-origin CSRF check matches browser `Origin` headers instead of returning `403`.

### 2. Connect a Remote Agent

Create a target under **Targets** to get a token (the UI generates ready-to-paste commands; you can also run `-agent -check` for a one-shot connectivity and runtime capability check).

#### Remote Docker Host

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

#### Remote Kubernetes Cluster

Apply the manifest below to the target cluster (or copy the pre-filled manifest from **Targets → Install cmd**):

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

Notes:
- The Deployment uses `replicas: 1` with `strategy.type: Recreate` so rolling updates never run two pods competing for the same agent token.
- `ClusterRoleBinding` grants `cluster-admin` by default for cross-namespace apply, pruning, and log streaming; replace it with a namespace-scoped `RoleBinding` if you want tighter RBAC.

### 3. Private Registries

The recommended way is adding credentials under **Settings → Registries** (encrypted globally, testable from the UI, and injected automatically for both local and remote agents).

<details>
<summary>Alternative: reuse host Docker credentials (~/.docker/config.json)</summary>

Docker credentials live in `~/.docker/config.json` (not in `docker.sock`):

- **Linux host** (after `docker login`): add `-v ~/.docker/config.json:/root/.docker/config.json:ro`.
- **Docker Desktop / keychain `credsStore`** (macOS, etc.): credentials live in the host keychain and cannot be mounted directly; generate a container-readable config once:

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

Then start Lane with `-v /var/lib/lane/.docker:/root/.docker:ro`.

</details>

## Configuration

### Server

| Variable | Default (Docker) | Description |
| :--- | :--- | :--- |
| `LANE_ADDR` | `:80` | HTTP listen address (`:8080` outside Docker) |
| `LANE_DB` | `/var/lib/lane/lane.db` | SQLite file path or `postgres://...` URL |
| `LANE_SECRET_KEY` | Auto-generated for SQLite / **required for Postgres** | Master encryption key for secrets, agent tokens, and registries; auto-saved to `.lane.key` beside SQLite DB, required when using `postgres://...` (generate with `openssl rand -hex 32`) so container recreates never lose decryption keys |
| `LANE_ENV` | `prod` | Runtime mode (`prod` outputs JSON logs; `dev` text logs outside Docker) |
| `LANE_LOG_LEVEL` | `info` | Log level (`debug` / `info` / `warn` / `error`) |

### Agent (`-agent` mode)

| Variable | Flag | Description |
| :--- | :--- | :--- |
| `LANE_AGENT_TOKEN` | `-token` | Self-contained agent token (embeds server URL and secret) |
| `LANE_AGENT_SERVER` | `-server` | Optional override for the **server URL embedded in the token** (e.g., token was created on `localhost` and the agent needs a LAN IP, domain, or cluster Service URL—no token reset required) |
| `LANE_AGENT_WORK_DIR` | `-work-dir` | Optional directory where the agent stores Compose project files |
| `LANE_AGENT_HOSTNAME` | `-hostname` | Optional host/node name reported to the server (injected via `spec.nodeName` in Kubernetes) |
| `LANE_AGENT_CA_CERT` | `-ca-cert` | Optional PEM CA certificate path for verifying self-signed HTTPS servers |
| `LANE_AGENT_INSECURE` | `-insecure-skip-verify` | Set to `true` to skip TLS verification (private/self-signed networks only) |

## Development

```sh
make deps   # install Go & frontend dependencies
make dev    # start backend (:8080) + Vite HMR (:5173)
make test   # run Go race tests & frontend typecheck
make build  # build single binary (bin/lane)
```

## License

[MITNC-1.1](./LICENSE) (Source-Available / Anti-Capture)
