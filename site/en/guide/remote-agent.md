# Remote Agent

Server and remote Agent share the same single binary and container image. Remote nodes connect out to your Lane server over standard HTTP/HTTPS long-polling—**no inbound ports on target hosts** and no reverse-proxy WebSocket configuration required for agent polling.

## 1. Create a Target and Get a Token

Open **Targets → Add target**:

1. Enter a target name (for example `prod-tokyo`) and select **Docker Compose** or **Kubernetes**.
2. Verify the embedded control-plane URL so the remote node can reach it.
3. Submit to generate a self-contained `LANE_AGENT_TOKEN` and copy-ready install command. You can reopen it anytime via **Install cmd**, or revoke and rotate it via **Reset secret**.

## 2. Connect a Remote Docker Host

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

Once connected, the target turns **Online** and reports its hostname, OS/architecture, Docker/Compose version, and working directory.

## 3. Connect a Remote Kubernetes Cluster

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
- The Deployment uses `replicas: 1` with `strategy.type: Recreate` so rolling updates never run two Pods competing for the same agent token.
- `ClusterRoleBinding` grants `cluster-admin` by default for cross-namespace apply, pruning, and log streaming; swap it for a namespace-scoped `RoleBinding` if you want tighter RBAC.

## 4. One-Shot Preflight Check (`-check`)

Verify token decoding, TLS settings, local runtime capabilities, and server handshake once before starting a long-lived agent:

```sh
docker run --rm \
  -e LANE_AGENT_TOKEN='<TOKEN>' \
  -v /var/run/docker.sock:/var/run/docker.sock \
  ghcr.io/hstarorg/lane:latest \
  -agent -check
```

## 5. Server URL Override and Self-Signed HTTPS

- **Override server URL**: If a token was generated on `localhost` and the remote host needs a LAN IP, domain, or cluster Service URL, set `-e LANE_AGENT_SERVER='https://lane.example.com'` (or `-server`) without resetting the token.
- **Self-signed HTTPS**: Mount your CA certificate and set `-e LANE_AGENT_CA_CERT=/etc/ssl/certs/lane-ca.pem`. For temporary private-network testing only, `-e LANE_AGENT_INSECURE=true` skips TLS verification.
