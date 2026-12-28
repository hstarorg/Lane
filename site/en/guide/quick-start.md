# Quick Start

Lane packages the Go backend, React UI, and remote Agent into a single multi-arch container image (`ghcr.io/hstarorg/lane:latest`, `linux/amd64` and `linux/arm64`).

## 1. Start the Server

### With `docker run` (default SQLite)

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

### With `compose.yaml`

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

### With External PostgreSQL

Pass a PostgreSQL connection URL via `LANE_DB`. You **must** also provide `LANE_SECRET_KEY` (generate one with `openssl rand -hex 32`):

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

::: warning `LANE_SECRET_KEY` is required for PostgreSQL
With SQLite, Lane auto-generates and persists `.lane.key` next to the database file. External PostgreSQL deployments rarely mount `/var/lib/lane`, so Lane requires an explicit `LANE_SECRET_KEY` on startup to prevent container recreates from losing decryption keys for registries, project secrets, and agent tokens.
:::

## 2. Create the Owner Account

Open `http://localhost:8080`. Lane redirects to `/setup` to create the sole owner account, then permanently locks `/setup`.

## 3. Built-In Local Targets

Lane probes the local environment on startup:

- **Local Docker (`local-docker`)**: Automatically enabled when `/var/run/docker.sock` is mounted and `docker compose` is available.
- **Local Kubernetes (`local-k8s`)**: Automatically enabled when Lane runs inside a Kubernetes cluster with a ServiceAccount, with no separate agent required.

## 4. Deploy Your First Project

1. Click **New project**, pick **Docker Compose** or **Kubernetes**, and select a delivery target (or leave it unassigned until later).
2. Edit native `compose.yaml` or multi-document `manifest.yaml` alongside `.env` (Kubernetes projects also include an encrypted Secrets panel).
3. Click **Save & Deploy** and follow the live 5-step deployment stream (Preflight → Prepare → Pull → Apply → Verify).
4. Once running, inspect reconciled container/Pod state, stream logs, run Start / Restart / Stop / Down, or open an interactive Bash terminal right in the browser.

::: tip About History Snapshots
Clicking **Restore to editor** loads the historical `manifest`, `k8s_namespace`, and `.env` snapshot back into the editor for review before redeploying. Snapshots do not store plaintext secrets; redeployments reuse the project's current secrets.
:::
