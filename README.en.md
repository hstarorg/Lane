# Lane

[中文](./README.md) | **English**

Lightweight self-hosted deployment and release platform for Docker Compose and Kubernetes.

Server and remote Agent share the same single binary and container image (`ghcr.io/hstarorg/lane`).

## Quick Start

### Server

```sh
docker run -d \
  --name lane \
  --restart unless-stopped \
  -p 8080:80 \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest
```

Open `http://localhost:8080` to finish initial setup. Mounting `/var/run/docker.sock` automatically enables the built-in local Docker target.

### Remote Agent

Create a target in **Targets** to get a token (or copy the generated Docker / Kubernetes command directly from the UI):

```sh
docker run -d \
  --name lane-agent \
  --restart unless-stopped \
  -v /var/lib/lane:/var/lib/lane \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest \
  -agent -token '<TOKEN>'
```

For Kubernetes, use the `kubectl apply` manifest generated in the UI (runs the same image with `args: ["-agent"]` and `LANE_AGENT_TOKEN`).

### Private Registries

The easiest way is adding credentials under **Settings → Registries** (encrypted globally, testable from the UI, and injected automatically for both local and remote agents).

To reuse host Docker credentials instead, note that credentials live in `~/.docker/config.json` (not in `docker.sock`):

- **Linux host** (after `docker login`): add `-v ~/.docker/config.json:/root/.docker/config.json:ro`.
- **Docker Desktop / keychain `credsStore`** (macOS, etc.): credentials are stored in the host keychain and cannot be mounted directly; generate a container-readable config once and mount `/var/lib/lane/.docker` as `/root/.docker`:

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

Then start Lane with `-v /var/lib/lane/.docker:/root/.docker:ro`.

## Configuration

| Variable | Default (Docker) | Description |
| :--- | :--- | :--- |
| `LANE_ADDR` | `:80` | HTTP listen address (`:8080` outside Docker) |
| `LANE_DB` | `/var/lib/lane/lane.db` | SQLite file path or `postgres://...` URL |
| `LANE_SECRET_KEY` | auto-generated | Optional encryption key for project secrets and registry credentials |
| `LANE_AGENT_TOKEN` | — | Agent token (alternative to `-token`) |
| `LANE_AGENT_SERVER` | — | Optional control plane URL override (alternative to `-server`) |

## Development

```sh
make deps   # install Go & frontend dependencies
make dev    # start backend (:8080) + Vite HMR (:5173)
make build  # build single binary (bin/lane)
```
