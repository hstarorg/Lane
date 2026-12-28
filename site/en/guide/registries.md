# Private Registries

Public images and any pre-authenticated host Docker credentials work automatically. For private images across local and remote nodes, store credentials centrally in Lane.

## 1. Add Registry Credentials in the UI (Recommended)

Open **Settings → Registries → Add registry**:

1. Pick a preset (Docker Hub / GHCR / Quay / GitLab) or enter any custom OCI v2 registry host (such as `registry.internal:5000`).
2. Enter your username and access token or password. Check **Allow insecure HTTP / self-signed TLS** for private HTTP or self-signed registries.
3. Click **Test** to verify live OCI v2 authentication (both Basic and Bearer token challenges are supported), then save.

Passwords are encrypted at rest with AES-256-GCM, never returned in list or edit responses, and redacted automatically from deployment logs and error messages.

## 2. How Injection Works on Deploy

- **Docker Compose (local and remote agents)**: During `pull` and `apply`, Lane writes a temporary `0700/0600` `DOCKER_CONFIG/config.json` merging any existing host auth entries with Lane's registries (Lane wins on matching hosts), while preserving host `cli-plugins` and reachable Docker contexts. The temporary directory is removed immediately after the step completes.
- **Kubernetes**: During `apply`, Lane syncs a `kubernetes.io/dockerconfigjson` Secret named `lane-registry-auth` in the project namespace and appends it to workload `imagePullSecrets` without removing any secrets you already declared.

## 3. Alternative: Mount Host `~/.docker/config.json`

If you prefer reusing host `docker login` credentials instead of storing them in Lane:

- **Linux hosts**: Mount `-v ~/.docker/config.json:/root/.docker/config.json:ro` on the Lane or `lane-agent` container.
- **macOS / Windows Docker Desktop**: Credentials live in the OS keychain (`credsStore`) and cannot be mounted directly into a Linux container. Generate a container-readable config once:

```sh
docker run --rm -it --entrypoint /usr/local/bin/docker \
  -v /var/lib/lane/.docker:/root/.docker \
  ghcr.io/hstarorg/lane:latest login ghcr.io
```

Then mount `-v /var/lib/lane/.docker:/root/.docker:ro` when starting Lane or `lane-agent`.
