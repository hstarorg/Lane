# 安全与反向代理

Lane 面向个人开发者单人自托管场景，去掉了多租户和复杂 RBAC，把精力集中在默认安全边界上。

## 1. 认证与会话安全

- **单一主人账号**：首次启动在 `/setup` 初始化后永久锁定注册入口。
- **密码保护**：使用 Argon2id（64 MiB 内存、3 次迭代）加盐哈希，内置并发槽位限制（峰值内存上限 256 MiB）与上下文超时取消，防止暴力请求耗尽内存；`/api/v1/auth/login` 与 `/api/v1/auth/setup` 默认启用限流（每 IP 5 次/分钟、突发 10 次）。
- **数据库会话与即时踢下线**：Cookie 采用 `HttpOnly`、`SameSite=Lax`（HTTPS 下自动启用 `Secure`）。在 **Settings → Active sessions** 可查看所有在线设备并单个或批量撤销，被撤销会话关联的实时部署 SSE 与容器日志流会立即中断。

## 2. 静态加密与日志脱敏

- 项目 Kubernetes Secrets、私有镜像仓库密码与可回查的远程 Agent Token 均经 **AES-256-GCM** 加密后落盘。
- 使用 SQLite 时主密钥自动生成在数据目录 `.lane.key`（权限 `0600`）；使用 PostgreSQL 时必须通过 `LANE_SECRET_KEY` 显式提供。
- 部署日志、失败错误消息与容器日志流均自动对项目 Secrets、仓库密码及对应 Base64 认证串执行脱敏替换。

## 3. Web 安全头与同源 CSRF 防护

服务端默认对所有响应注入以下安全头：

- `X-Content-Type-Options: nosniff`
- `X-Frame-Options: DENY`
- `Referrer-Policy: same-origin`

所有状态变更接口（`POST` / `PUT` / `PATCH` / `DELETE`，豁免 Bearer 鉴权的 `/api/v1/agent/*`）内置 `Sec-Fetch-Site` 与 `Origin` 同源校验，跨站请求直接返回 `403`。交互式终端 WebSocket 同样校验同源。

## 4. 反向代理配置（Nginx / Caddy）

### Nginx 示例

::: warning 必须透传原始 `Host` 头
如果 Nginx 漏配 `proxy_set_header Host $http_host;`，后端看到的 `Host` 会变成上游地址（如 `127.0.0.1:8080`），导致与浏览器 `Origin` 不一致，所有写接口会返回 `403 cross-origin request blocked`。
:::

```nginx
server {
    listen 443 ssl http2;
    server_name lane.example.com;

    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_http_version 1.1;

        # 必填：保证同源 CSRF 与 WebSocket 校验通过
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;

        # 交互式容器终端（Bash）需要 WebSocket 升级
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";

        # 防止长连接 SSE 日志流与 Agent 长轮询被提前掐断
        proxy_buffering off;
        proxy_read_timeout 3600s;
    }
}
```

### Caddy 示例

Caddy 默认自动透传 `Host` 头并支持 WebSocket 与流式响应，配置最为简洁：

```caddyfile
lane.example.com {
    reverse_proxy 127.0.0.1:8080 {
        flush_interval -1
    }
}
```
