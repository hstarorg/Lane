import {
  useCallback,
  useMemo,
  useState,
  type ReactNode,
} from "react"
import {
  ProjectStoreContext,
  type CreateProjectInput,
  type CreateTargetInput,
  type ProjectStoreValue,
} from "./store-context"
import { starterManifest } from "./templates"
import type {
  Project,
  Release,
  ReleaseStep,
  TargetSummary,
  TargetType,
} from "./types"

const INITIAL_TARGETS: TargetSummary[] = [
  {
    id: 1,
    name: "local-docker",
    target_type: "docker_compose",
    mode: "local",
    status: "online",
    is_online: true,
    runtime_version: "Docker 27.5 · Compose v2.32",
    agent_info: {
      hostname: "lane-server",
      os: "linux",
      arch: "arm64",
      agent_version: "built-in",
      runtime_version: "Docker 27.5.1 · Compose v2.32.4",
      work_dir: "/var/lib/lane/projects",
    },
    last_seen_at: "2026-12-25T15:10:00Z",
    created_at: "2026-11-10T08:00:00Z",
  },
  {
    id: 2,
    name: "hk-vps-01",
    target_type: "docker_compose",
    mode: "agent",
    status: "online",
    is_online: true,
    runtime_version: "Docker 27.4 · Compose v2.31",
    agent_info: {
      hostname: "hk-edge-01.internal",
      os: "linux",
      arch: "amd64",
      agent_version: "v0.1.0",
      runtime_version: "Docker 27.4.0 · Compose v2.31.0",
      work_dir: "/var/lib/lane/projects",
    },
    last_seen_at: "2026-12-25T15:14:40Z",
    created_at: "2026-11-22T14:20:00Z",
  },
  {
    id: 3,
    name: "local-k8s",
    target_type: "kubernetes",
    mode: "local",
    status: "online",
    is_online: true,
    runtime_version: "Kubernetes v1.32.1",
    agent_info: {
      hostname: "lane-control-plane-0",
      os: "linux",
      arch: "arm64",
      agent_version: "built-in",
      runtime_version: "Kubernetes v1.32.1",
      work_dir: "in-cluster",
    },
    last_seen_at: "2026-12-25T15:10:00Z",
    created_at: "2026-11-10T08:00:00Z",
  },
  {
    id: 4,
    name: "prod-k8s-sg",
    target_type: "kubernetes",
    mode: "agent",
    status: "offline",
    is_online: false,
    runtime_version: "Kubernetes v1.31.4",
    agent_info: {
      hostname: "sg-cluster-agent-6f9c8d",
      os: "linux",
      arch: "amd64",
      agent_version: "v0.1.0",
      runtime_version: "Kubernetes v1.31.4",
      work_dir: "in-cluster",
    },
    last_seen_at: "2026-12-25T11:30:00Z",
    created_at: "2026-12-01T09:15:00Z",
  },
  {
    id: 5,
    name: "tokyo-docker-new",
    target_type: "docker_compose",
    mode: "agent",
    status: "waiting",
    is_online: false,
    runtime_version: "",
    agent_info: {
      hostname: "",
      os: "",
      arch: "",
      agent_version: "",
      runtime_version: "",
      work_dir: "",
    },
    last_seen_at: null,
    created_at: "2026-12-25T14:55:00Z",
  },
]

const BLOG_API_COMPOSE = `services:
  api:
    image: ghcr.io/acme/blog-api:\${VERSION:-1.4.2}
    restart: unless-stopped
    ports:
      - "3000:3000"
    environment:
      LOG_LEVEL: \${LOG_LEVEL:-info}
      PUBLIC_URL: \${PUBLIC_URL}
      DATABASE_URL: \${DATABASE_URL}
    healthcheck:
      test: ["CMD-SHELL", "wget -qO- http://127.0.0.1:3000/healthz || exit 1"]
      interval: 10s
      timeout: 3s
      retries: 3
`

const ANALYTICS_K8S = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: analytics-worker
spec:
  replicas: 2
  selector:
    matchLabels:
      app: analytics-worker
  template:
    metadata:
      labels:
        app: analytics-worker
    spec:
      containers:
        - name: worker
          image: ghcr.io/acme/analytics-worker:\${VERSION:-2.1.0}
          env:
            - name: BATCH_SIZE
              value: "\${BATCH_SIZE:-500}"
          envFrom:
            - secretRef:
                name: analytics-worker-secrets
---
apiVersion: v1
kind: Service
metadata:
  name: analytics-worker
spec:
  selector:
    app: analytics-worker
  ports:
    - port: 9090
      targetPort: 9090
`

const REDIS_COMPOSE = `services:
  redis:
    image: redis:\${VERSION:-7.4-alpine}
    restart: unless-stopped
    command: ["redis-server", "--appendonly", "yes"]
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data

volumes:
  redis_data:
`

function buildSucceededSteps(
  targetType: TargetType,
  projectName: string,
  targetName: string,
  namespace: string,
  version: string,
): ReleaseStep[] {
  if (targetType === "docker_compose") {
    return [
      {
        id: 1,
        step_order: 1,
        step_key: "preflight",
        step_name: "Preflight check",
        status: "succeeded",
        error_message: "",
        duration_ms: 420,
        log_text: `[preflight] target=${targetName} (online)\n[preflight] docker compose version v2.32.0\n[preflight] workspace /var/lib/lane/projects/${projectName} writable`,
      },
      {
        id: 2,
        step_order: 2,
        step_key: "prepare",
        step_name: "Render & validate config",
        status: "succeeded",
        error_message: "",
        duration_ms: 680,
        log_text: `[prepare] rendered compose.yaml (VERSION=${version})\n[prepare] wrote .env (mode 0600, 2 plaintext vars, secrets masked ***)\n[prepare] docker compose -p ${projectName} config --quiet OK`,
      },
      {
        id: 3,
        step_order: 3,
        step_key: "pull",
        step_name: "Pull images",
        status: "succeeded",
        error_message: "",
        duration_ms: 4120,
        log_text: `[pull] Pulling service image for ${projectName} (${version})...\n[pull] Digest: sha256:9b34f8e1a2c90437f2f6a20b56a01e7f5a91f108\n[pull] Status: Image is up to date`,
      },
      {
        id: 4,
        step_order: 4,
        step_key: "apply",
        step_name: "Apply stack changes",
        status: "succeeded",
        error_message: "",
        duration_ms: 1940,
        log_text: `[apply] docker compose -p ${projectName} up -d --remove-orphans\n[+] Running 2/2\n ✔ Network ${projectName}_default  Created\n ✔ Container ${projectName}-1      Started`,
      },
      {
        id: 5,
        step_order: 5,
        step_key: "verify",
        step_name: "Verify readiness",
        status: "succeeded",
        error_message: "",
        duration_ms: 2350,
        log_text: `[verify] polling container health for project ${projectName}...\n[verify] container ${projectName}-1 state=running health=healthy\n[verify] release verified successfully`,
      },
    ]
  }

  return [
    {
      id: 1,
      step_order: 1,
      step_key: "preflight",
      step_name: "Preflight check",
      status: "succeeded",
      error_message: "",
      duration_ms: 510,
      log_text: `[preflight] target=${targetName} (online)\n[preflight] apiserver reachable (Kubernetes v1.32.1)\n[preflight] namespace "${namespace}" active`,
    },
    {
      id: 2,
      step_order: 2,
      step_key: "prepare",
      step_name: "Render & dry-run manifests",
      status: "succeeded",
      error_message: "",
      duration_ms: 890,
      log_text: `[prepare] injected label lane.io/project=${projectName}\n[prepare] synced Secret/${projectName}-secrets (values masked ***)\n[prepare] server-side dry-run passed for 2 resources`,
    },
    {
      id: 3,
      step_order: 3,
      step_key: "pull",
      step_name: "Verify image references",
      status: "succeeded",
      error_message: "",
      duration_ms: 340,
      log_text: `[pull] checked image references for version=${version}\n[pull] all workload references valid`,
    },
    {
      id: 4,
      step_order: 4,
      step_key: "apply",
      step_name: "Server-side apply & prune",
      status: "succeeded",
      error_message: "",
      duration_ms: 1750,
      log_text: `[apply] deployment.apps/${projectName} configured (namespace=${namespace})\n[apply] service/${projectName} unchanged\n[apply] pruned 0 orphaned resources`,
    },
    {
      id: 5,
      step_order: 5,
      step_key: "verify",
      step_name: "Wait for rollout",
      status: "succeeded",
      error_message: "",
      duration_ms: 5280,
      log_text: `[verify] waiting for deployment/${projectName} rollout...\n[verify] 2/2 pods Ready\n[verify] rollout complete`,
    },
  ]
}

const INITIAL_PROJECTS: Project[] = [
  {
    id: 1,
    name: "blog-api",
    display_name: "Blog API",
    description: "Public Markdown blog API and RSS feed generator.",
    target_type: "docker_compose",
    target_id: 1,
    state: "running",
    manifest_yaml: BLOG_API_COMPOSE,
    k8s_namespace: "default",
    env_vars: {
      LOG_LEVEL: "info",
      PUBLIC_URL: "https://blog.example.com",
    },
    secret_keys: ["DATABASE_URL", "SMTP_PASSWORD"],
    current_release_id: 102,
    created_at: "2026-11-18T09:15:00Z",
    updated_at: "2026-12-25T12:20:00Z",
  },
  {
    id: 2,
    name: "analytics-worker",
    display_name: "Analytics Worker",
    description: "Async event ingestion and hourly rollup worker.",
    target_type: "kubernetes",
    target_id: 3,
    state: "running",
    manifest_yaml: ANALYTICS_K8S,
    k8s_namespace: "prod",
    env_vars: {
      BATCH_SIZE: "500",
      FLUSH_INTERVAL: "30s",
    },
    secret_keys: ["CLICKHOUSE_TOKEN"],
    current_release_id: 201,
    created_at: "2026-11-29T16:40:00Z",
    updated_at: "2026-12-25T14:10:00Z",
  },
  {
    id: 3,
    name: "redis-cache",
    display_name: "Redis Cache",
    description: "Shared ephemeral cache on Hong Kong edge host.",
    target_type: "docker_compose",
    target_id: 2,
    state: "stopped",
    manifest_yaml: REDIS_COMPOSE,
    k8s_namespace: "default",
    env_vars: {},
    secret_keys: [],
    current_release_id: 301,
    created_at: "2026-12-03T11:00:00Z",
    updated_at: "2026-12-22T08:45:00Z",
  },
  {
    id: 4,
    name: "webhook-relay",
    display_name: "Webhook Relay",
    description: "Lightweight outbound webhook forwarder waiting for first deploy.",
    target_type: "kubernetes",
    target_id: 3,
    state: "inactive",
    manifest_yaml: starterManifest("kubernetes", "webhook-relay"),
    k8s_namespace: "staging",
    env_vars: {
      MAX_RETRIES: "3",
    },
    secret_keys: ["SIGNING_SECRET"],
    current_release_id: null,
    created_at: "2026-12-24T10:00:00Z",
    updated_at: "2026-12-24T10:00:00Z",
  },
]

const INITIAL_RELEASES: Release[] = [
  {
    id: 102,
    project_id: 1,
    target_id: 1,
    target_name: "local-docker",
    seq: 12,
    version: "1.4.2",
    note: "Upgrade base runtime image and tighten healthcheck timeout",
    status: "succeeded",
    snapshot_manifest: BLOG_API_COMPOSE,
    snapshot_k8s_namespace: "default",
    snapshot_env_vars: {
      LOG_LEVEL: "info",
      PUBLIC_URL: "https://blog.example.com",
    },
    error_message: "",
    created_at: "2026-12-25T12:20:00Z",
    finished_at: "2026-12-25T12:20:10Z",
    steps: buildSucceededSteps(
      "docker_compose",
      "blog-api",
      "local-docker",
      "default",
      "1.4.2",
    ),
  },
  {
    id: 101,
    project_id: 1,
    target_id: 1,
    target_name: "local-docker",
    seq: 11,
    version: "1.4.1",
    note: "Attempted release with typo in image tag",
    status: "failed",
    snapshot_manifest: BLOG_API_COMPOSE.replace("1.4.2", "1.4.1"),
    snapshot_k8s_namespace: "default",
    snapshot_env_vars: {
      LOG_LEVEL: "debug",
      PUBLIC_URL: "https://blog.example.com",
    },
    error_message: "manifest for ghcr.io/acme/blog-api:1.4.1 not found",
    created_at: "2026-12-24T18:05:00Z",
    finished_at: "2026-12-24T18:05:04Z",
    steps: [
      {
        id: 1,
        step_order: 1,
        step_key: "preflight",
        step_name: "Preflight check",
        status: "succeeded",
        error_message: "",
        duration_ms: 380,
        log_text:
          "[preflight] target=local-docker (online)\n[preflight] docker compose ready",
      },
      {
        id: 2,
        step_order: 2,
        step_key: "prepare",
        step_name: "Render & validate config",
        status: "succeeded",
        error_message: "",
        duration_ms: 520,
        log_text: "[prepare] rendered compose.yaml (VERSION=1.4.1)",
      },
      {
        id: 3,
        step_order: 3,
        step_key: "pull",
        step_name: "Pull images",
        status: "failed",
        error_message: "manifest for ghcr.io/acme/blog-api:1.4.1 not found",
        duration_ms: 1840,
        log_text:
          "[pull] Pulling ghcr.io/acme/blog-api:1.4.1...\n[pull] ERROR: manifest unknown: manifest for ghcr.io/acme/blog-api:1.4.1 not found\n[pull] Aborting release; existing running containers untouched.",
      },
      {
        id: 4,
        step_order: 4,
        step_key: "apply",
        step_name: "Apply stack changes",
        status: "skipped",
        error_message: "",
        duration_ms: 0,
        log_text: "",
      },
      {
        id: 5,
        step_order: 5,
        step_key: "verify",
        step_name: "Verify readiness",
        status: "skipped",
        error_message: "",
        duration_ms: 0,
        log_text: "",
      },
    ],
  },
  {
    id: 201,
    project_id: 2,
    target_id: 3,
    target_name: "local-k8s",
    seq: 8,
    version: "2.1.0",
    note: "Scale replicas to 2 in prod namespace",
    status: "succeeded",
    snapshot_manifest: ANALYTICS_K8S.replace("500", "250"),
    snapshot_k8s_namespace: "prod",
    snapshot_env_vars: {
      BATCH_SIZE: "250",
      FLUSH_INTERVAL: "30s",
    },
    error_message: "",
    created_at: "2026-12-24T09:00:00Z",
    finished_at: "2026-12-24T09:00:09Z",
    steps: buildSucceededSteps(
      "kubernetes",
      "analytics-worker",
      "local-k8s",
      "prod",
      "2.1.0",
    ),
  },
  {
    id: 301,
    project_id: 3,
    target_id: 2,
    target_name: "hk-vps-01",
    seq: 4,
    version: "7.4-alpine",
    note: "Enable AOF persistence",
    status: "succeeded",
    snapshot_manifest: REDIS_COMPOSE,
    snapshot_k8s_namespace: "default",
    snapshot_env_vars: {},
    error_message: "",
    created_at: "2026-12-22T08:45:00Z",
    finished_at: "2026-12-22T08:45:07Z",
    steps: buildSucceededSteps(
      "docker_compose",
      "redis-cache",
      "hk-vps-01",
      "default",
      "7.4-alpine",
    ),
  },
]

export function ProjectStoreProvider({ children }: { children: ReactNode }) {
  // shortcut: local in-memory mock store until /api/v1/{projects,targets,releases} are wired
  const [targets, setTargets] = useState<TargetSummary[]>(INITIAL_TARGETS)
  const [projects, setProjects] = useState<Project[]>(INITIAL_PROJECTS)
  const [releases, setReleases] = useState<Release[]>(INITIAL_RELEASES)

  const getProjectByName = useCallback(
    (name: string) => projects.find((p) => p.name === name),
    [projects],
  )

  const getTargetById = useCallback(
    (id: number) => targets.find((t) => t.id === id),
    [targets],
  )

  const getProjectReleases = useCallback(
    (projectId: number) =>
      releases
        .filter((r) => r.project_id === projectId)
        .sort((a, b) => b.seq - a.seq),
    [releases],
  )

  const getCurrentRelease = useCallback(
    (project: Project) =>
      project.current_release_id === null
        ? undefined
        : releases.find((r) => r.id === project.current_release_id),
    [releases],
  )

  const createProject = useCallback((input: CreateProjectInput): Project => {
    const now = new Date().toISOString()
    const created: Project = {
      id: Date.now(),
      name: input.name,
      display_name: input.display_name.trim() || input.name,
      description: input.description.trim(),
      target_type: input.target_type,
      target_id: input.target_id,
      state: "inactive",
      manifest_yaml: input.use_starter_template
        ? starterManifest(input.target_type, input.name)
        : "",
      k8s_namespace:
        input.target_type === "kubernetes"
          ? input.k8s_namespace.trim() || "default"
          : "default",
      env_vars: {},
      secret_keys: [],
      current_release_id: null,
      created_at: now,
      updated_at: now,
    }
    setProjects((prev) => [created, ...prev])
    return created
  }, [])

  const updateProjectConfig = useCallback(
    (
      projectId: number,
      patch: Partial<
        Pick<
          Project,
          | "display_name"
          | "description"
          | "target_id"
          | "k8s_namespace"
          | "manifest_yaml"
          | "env_vars"
          | "secret_keys"
        >
      >,
    ) => {
      const now = new Date().toISOString()
      setProjects((prev) =>
        prev.map((p) =>
          p.id === projectId ? { ...p, ...patch, updated_at: now } : p,
        ),
      )
    },
    [],
  )

  const triggerRelease = useCallback(
    (projectId: number, input: { version: string; note: string }): Release => {
      const project = projects.find((p) => p.id === projectId)
      if (!project) {
        throw new Error("Project not found")
      }
      const target = targets.find((t) => t.id === project.target_id)
      const prevReleases = releases.filter((r) => r.project_id === projectId)
      const nextSeq =
        prevReleases.reduce((maxSeq, r) => Math.max(maxSeq, r.seq), 0) + 1
      const version = input.version.trim() || `r${nextSeq}`
      const now = new Date().toISOString()

      const nextRelease: Release = {
        id: Date.now(),
        project_id: project.id,
        target_id: project.target_id,
        target_name: target?.name ?? `target-${project.target_id}`,
        seq: nextSeq,
        version,
        note: input.note.trim(),
        status: "succeeded",
        snapshot_manifest: project.manifest_yaml,
        snapshot_k8s_namespace: project.k8s_namespace,
        snapshot_env_vars: { ...project.env_vars },
        error_message: "",
        created_at: now,
        finished_at: now,
        steps: buildSucceededSteps(
          project.target_type,
          project.name,
          target?.name ?? "local",
          project.k8s_namespace,
          version,
        ),
      }

      setReleases((prev) => [nextRelease, ...prev])
      setProjects((prev) =>
        prev.map((p) =>
          p.id === projectId
            ? {
                ...p,
                state: "running",
                current_release_id: nextRelease.id,
                updated_at: now,
              }
            : p,
        ),
      )
      return nextRelease
    },
    [projects, releases, targets],
  )

  const runRuntimeAction = useCallback(
    (projectId: number, action: "restart" | "stop" | "down") => {
      setProjects((prev) =>
        prev.map((p) => {
          if (p.id !== projectId) return p
          if (action === "restart") return { ...p, state: "running" }
          if (action === "stop") return { ...p, state: "stopped" }
          return { ...p, state: "inactive", current_release_id: null }
        }),
      )
    },
    [],
  )

  const deleteProject = useCallback((projectId: number) => {
    setProjects((prev) => prev.filter((p) => p.id !== projectId))
    setReleases((prev) => prev.filter((r) => r.project_id !== projectId))
  }, [])

  const createTarget = useCallback((input: CreateTargetInput): TargetSummary => {
    const created: TargetSummary = {
      id: Date.now(),
      name: input.name.trim(),
      target_type: input.target_type,
      mode: "agent",
      status: "waiting",
      is_online: false,
      runtime_version: "",
      agent_info: {
        hostname: "",
        os: "",
        arch: "",
        agent_version: "",
        runtime_version: "",
        work_dir: "",
      },
      last_seen_at: null,
      created_at: new Date().toISOString(),
    }
    setTargets((prev) => [...prev, created])
    return created
  }, [])

  const renameTarget = useCallback((targetId: number, name: string) => {
    const clean = name.trim()
    if (!clean) return
    setTargets((prev) =>
      prev.map((t) => (t.id === targetId ? { ...t, name: clean } : t)),
    )
  }, [])

  const resetTargetToken = useCallback((targetId: number) => {
    // Disconnecting active agent on token rotation returns it to offline/waiting until re-authenticated.
    setTargets((prev) =>
      prev.map((t) =>
        t.id === targetId && t.mode === "agent"
          ? {
              ...t,
              is_online: false,
              status: t.last_seen_at ? "offline" : "waiting",
            }
          : t,
      ),
    )
  }, [])

  const deleteTarget = useCallback((targetId: number) => {
    setTargets((prev) => prev.filter((t) => t.id !== targetId))
  }, [])

  const value = useMemo<ProjectStoreValue>(
    () => ({
      projects,
      targets,
      releases,
      getProjectByName,
      getTargetById,
      getProjectReleases,
      getCurrentRelease,
      createProject,
      updateProjectConfig,
      triggerRelease,
      runRuntimeAction,
      deleteProject,
      createTarget,
      renameTarget,
      resetTargetToken,
      deleteTarget,
    }),
    [
      projects,
      targets,
      releases,
      getProjectByName,
      getTargetById,
      getProjectReleases,
      getCurrentRelease,
      createProject,
      updateProjectConfig,
      triggerRelease,
      runRuntimeAction,
      deleteProject,
      createTarget,
      renameTarget,
      resetTargetToken,
      deleteTarget,
    ],
  )

  return (
    <ProjectStoreContext.Provider value={value}>
      {children}
    </ProjectStoreContext.Provider>
  )
}
