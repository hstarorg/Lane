import type { TargetType } from "./types"

export function starterManifest(
  targetType: TargetType,
  projectName = "${PROJECT_NAME}",
): string {
  if (targetType === "docker_compose") {
    return `services:
  app:
    image: nginx:\${VERSION:-1.27-alpine}
    restart: unless-stopped
    ports:
      - "8080:80"
    environment:
      APP_ENV: \${APP_ENV:-production}
    healthcheck:
      test: ["CMD-SHELL", "wget -qO- http://127.0.0.1/ >/dev/null 2>&1 || exit 1"]
      interval: 10s
      timeout: 3s
      retries: 3
`
  }

  return `apiVersion: apps/v1
kind: Deployment
metadata:
  name: ${projectName}
spec:
  replicas: 1
  selector:
    matchLabels:
      app: ${projectName}
  template:
    metadata:
      labels:
        app: ${projectName}
    spec:
      containers:
        - name: app
          image: nginx:\${VERSION:-1.27-alpine}
          ports:
            - containerPort: 80
          envFrom:
            - configMapRef:
                name: ${projectName}-env
                optional: true
            - secretRef:
                name: ${projectName}-secrets
                optional: true
---
apiVersion: v1
kind: Service
metadata:
  name: ${projectName}
spec:
  selector:
    app: ${projectName}
  ports:
    - port: 80
      targetPort: 80
`
}
