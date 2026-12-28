import i18n from "@/i18n"
import type { TargetType } from "./types"

export function decodeAgentToken(token: string): {
  serverUrl: string
  secret: string
} | null {
  try {
    const padded = token
      .replace(/-/g, "+")
      .replace(/_/g, "/")
      .padEnd(Math.ceil(token.length / 4) * 4, "=")
    const binary = atob(padded)
    const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0))
    const parsed = JSON.parse(new TextDecoder().decode(bytes)) as {
      server_url?: string
      secret?: string
    }
    if (!parsed.secret) return null
    return {
      serverUrl: parsed.server_url ?? "",
      secret: parsed.secret,
    }
  } catch {
    return null
  }
}

export function encodeAgentToken(serverUrl: string, secret: string): string {
  const cleanUrl = serverUrl.trim().replace(/\/+$/, "")
  const payload = JSON.stringify({ server_url: cleanUrl, secret })
  const bytes = new TextEncoder().encode(payload)
  let binary = ""
  for (const b of bytes) {
    binary += String.fromCharCode(b)
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "")
}

export function buildInstallCommand(
  targetType: TargetType,
  token: string,
  targetName: string,
): string {
  if (targetType === "docker_compose") {
    return `docker run -d \\
  --name lane-agent-${targetName} \\
  --restart unless-stopped \\
  -e LANE_AGENT_TOKEN='${token}' \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  -v /var/lib/lane:/var/lib/lane \\
  ghcr.io/hstarorg/lane:latest \\
  -agent`
  }

  return `kubectl apply -f - <<'EOF'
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
  token: "${token}"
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
EOF`
}

export function formatLastSeen(iso: string | null): string {
  if (!iso) return i18n.t("common.neverConnected")
  const diffMs = Date.now() - new Date(iso).getTime()
  const secs = Math.max(0, Math.floor(diffMs / 1000))
  if (secs < 60) return i18n.t("common.secondsAgo", { count: secs })
  const mins = Math.floor(secs / 60)
  if (mins < 60) return i18n.t("common.minutesAgo", { count: mins })
  const hours = Math.floor(mins / 60)
  if (hours < 24) return i18n.t("common.hoursAgo", { count: hours })
  const days = Math.floor(hours / 24)
  return i18n.t("common.daysAgo", { count: days })
}
