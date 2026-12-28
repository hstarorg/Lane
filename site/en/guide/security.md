# Security & Reverse Proxy

Lane is built for single-owner self-hosting—skipping multi-tenant RBAC bloat in favor of strong, default-on security boundaries.

## 1. Authentication & Sessions

- **Single owner account**: Initialized once at `/setup`, after which `/setup` is permanently locked.
- **Password hashing & rate limiting**: Passwords use salted Argon2id (64 MiB, 3 iterations) with a bounded concurrency semaphore (capping peak memory at 256 MiB) and context-aware wait timeouts. `/api/v1/auth/login` and `/api/v1/auth/setup` are rate-limited to 5 req/min sustained (burst 10) per IP.
- **Database-backed sessions & instant revocation**: Session cookies use `HttpOnly` and `SameSite=Lax` (`Secure` automatically on HTTPS). View all active devices in **Settings → Active sessions** and revoke one or all other sessions—any live release SSE or container log stream tied to a revoked session disconnects immediately.

## 2. Encryption at Rest & Redaction

- Kubernetes project Secrets, private registry passwords, and retrievable agent tokens are encrypted with **AES-256-GCM**.
- SQLite auto-creates a `0600` `.lane.key` beside the database file; PostgreSQL requires an explicit `LANE_SECRET_KEY`.
- Project secrets, registry passwords, and base64-encoded auth strings are automatically redacted from step logs, failure errors, and container log streams.

## 3. Security Headers & Same-Origin CSRF Protection

Every HTTP response includes:

- `X-Content-Type-Options: nosniff`
- `X-Frame-Options: DENY`
- `Referrer-Policy: same-origin`

All state-changing routes (`POST`, `PUT`, `PATCH`, `DELETE`, excluding Bearer-authenticated `/api/v1/agent/*`) enforce `Sec-Fetch-Site` and `Origin` same-origin checks and reject cross-site requests with `403`. Interactive terminal WebSocket upgrades also enforce same-origin validation.

## 4. Reverse Proxy Configuration (Nginx / Caddy)

### Nginx

::: warning Preserve the original `Host` header
If Nginx omits `proxy_set_header Host $http_host;`, the upstream `Host` becomes `127.0.0.1:8080`, which no longer matches the browser's `Origin` header and causes state-changing API calls to return `403 cross-origin request blocked`.
:::

```nginx
server {
    listen 443 ssl http2;
    server_name lane.example.com;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;

        # Required for same-origin CSRF and WebSocket origin checks
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # WebSocket upgrade for the interactive container Bash terminal
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";

        # Keep live SSE log streams and agent long-polling connections open
        proxy_buffering off;
        proxy_read_timeout 3600s;
    }
}
```

### Caddy

Caddy preserves the original `Host` header and supports WebSockets out of the box:

```caddyfile
lane.example.com {
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```
