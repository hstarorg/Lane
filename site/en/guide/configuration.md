# Configuration

Lane can be configured via environment variables or CLI flags. CLI flags take precedence over environment variables.

## Server

| Environment Variable | Flag | Default (Docker / Binary) | Description |
| :--- | :--- | :--- | :--- |
| `LANE_ADDR` | `-addr` | `:80` / `:8080` | HTTP listen address |
| `LANE_DB` | `-db` | `/var/lib/lane/lane.db` / `data/lane.db` | SQLite file path or `postgres://...` URL |
| `LANE_SECRET_KEY` | — | Auto-generated for SQLite / **required for Postgres** | Master encryption key; required when using PostgreSQL (generate with `openssl rand -hex 32`) |
| `LANE_ENV` | `-env` | `prod` / `dev` | Runtime mode (`prod` outputs JSON logs; `dev` outputs text logs) |
| `LANE_LOG_LEVEL` | `-log-level` | `info` | Log level (`debug` / `info` / `warn` / `error`) |

## Remote Agent (`-agent` mode)

| Environment Variable | Flag | Description |
| :--- | :--- | :--- |
| `LANE_AGENT` | `-agent` | Set to `true` or pass `-agent` to run as an outbound remote execution agent |
| — | `-check` | Combined with `-agent`, runs a one-shot connectivity and runtime capability check and exits |
| `LANE_AGENT_TOKEN` | `-token` | Self-contained agent token embedding server URL and secret |
| `LANE_AGENT_SERVER` | `-server` | Optional override for the server URL embedded in the token (no token reset needed) |
| `LANE_AGENT_WORK_DIR` | `-work-dir` | Optional directory where the agent stores Compose project files |
| `LANE_AGENT_HOSTNAME` | `-hostname` | Optional host or node name reported to the control plane |
| `LANE_AGENT_CA_CERT` | `-ca-cert` | Optional PEM CA certificate path for verifying self-signed HTTPS servers |
| `LANE_AGENT_INSECURE` | `-insecure-skip-verify` | Set to `true` to skip TLS verification (private/self-signed networks only) |

## Operations Endpoints & CLI

Print version:

```sh
lane -version
```

Unauthenticated health probes:

- `GET /healthz`: Liveness probe, returns `200 {"status":"ok"}`.
- `GET /readyz`: Readiness probe checking database connectivity, returns `200 {"status":"ready"}` or `503`.
