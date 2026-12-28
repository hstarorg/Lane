<script setup lang="ts">
import { computed, ref } from 'vue'
import { useData } from 'vitepress'

const { lang } = useData()
const isEn = computed(() => lang.value.startsWith('en'))

interface ScreenItem {
  id: string
  label: string
  src: string
  alt: string
  caption: string
}

interface StartTab {
  id: string
  label: string
  summary: string
  code: string
}

const copy = computed(() => {
  if (isEn.value) {
    return {
      heroTitle: 'One binary to deploy Docker Compose and Kubernetes.',
      heroDesc:
        'Lane is a lightweight self-hosted deployment platform built for solo developers. Manage local or remote hosts with native YAML, live logs, built-in container Bash, and zero inbound firewall ports.',
      primaryCta: 'Quick Start',
      primaryHref: '/en/guide/quick-start',
      secondaryCta: 'GitHub',
      docsHref: '/en/guide/quick-start',
      agentHref: '/en/guide/remote-agent',
      securityHref: '/en/guide/security',
      copyLabel: 'Copy',
      copiedLabel: 'Copied',
      heroCmd:
        'docker run -d --name lane --restart unless-stopped -p 8080:80 -v /var/lib/lane:/var/lib/lane -v /var/run/docker.sock:/var/run/docker.sock ghcr.io/hstarorg/lane:latest',
      screens: [
        {
          id: 'overview',
          label: 'Overview',
          src: '/images/overview.png',
          alt: 'Lane workspace overview',
          caption: 'See every project state, online target count, and recent deployments in one quiet view.',
        },
        {
          id: 'edit',
          label: 'Editor',
          src: '/images/edit.png',
          alt: 'Lane Compose and Kubernetes manifest editor',
          caption: 'Edit native compose.yaml or multi-document manifest.yaml alongside .env and encrypted Kubernetes secrets.',
        },
        {
          id: 'deploy',
          label: 'Deployments',
          src: '/images/deploy.png',
          alt: 'Lane 5-step live deployment progress',
          caption: 'Follow 5-step live deployment logs, cancel in-flight releases, or restore any earlier manifest snapshot to the editor.',
        },
        {
          id: 'targets',
          label: 'Targets',
          src: '/images/targets.png',
          alt: 'Lane remote and local deployment targets',
          caption: 'Add remote Docker or Kubernetes nodes with a single generated command and rotate secrets anytime.',
        },
        {
          id: 'bash',
          label: 'Terminal',
          src: '/images/bash.png',
          alt: 'Lane interactive container Bash terminal',
          caption: 'Open an interactive PTY shell inside any running container or Pod, including across remote agents.',
        },
      ] as ScreenItem[],
      archTitle: 'No inbound ports on remote servers',
      archDesc:
        'The same binary runs as both server and remote agent. Each target dials out to your Lane server over standard HTTP or HTTPS long-polling, so private LAN boxes, NAT VPS nodes, and remote clusters connect without exposing SSH or Docker sockets.',
      archPoints: [
        {
          title: 'Single image for server and agent',
          body: 'Pass -agent with a self-contained token. No separate daemon packages, custom TLS mesh, or reverse-proxy WebSocket tuning required.',
        },
        {
          title: 'Local targets work automatically',
          body: 'Mount /var/run/docker.sock or deploy Lane inside a Kubernetes cluster with a ServiceAccount and the local target registers itself.',
        },
      ],
      svgServer: 'Lane Server',
      svgServerSub: 'Single binary · SQLite / Postgres',
      svgOutbound: 'Outbound HTTP/HTTPS long-poll',
      svgNoPorts: 'Zero inbound ports',
      svgDocker: 'Remote Docker Host',
      svgDockerSub: 'lane -agent · Docker Compose',
      svgK8s: 'Remote Kubernetes',
      svgK8sSub: 'lane -agent · Server-Side Apply',
      featuresTitle: 'Designed to stay out of your way',
      features: [
        {
          title: 'Native YAML, zero lock-in',
          body: 'Keep standard compose.yaml and Kubernetes manifests. Lane renders variables, injects private registry credentials, and runs docker compose or kubectl Server-Side Apply directly.',
        },
        {
          title: 'Live operations built in',
          body: 'Reconciled container and Pod status, streaming logs with automatic secret redaction, instant start/restart/stop/down controls, and an interactive PTY Bash terminal.',
        },
        {
          title: 'Encrypted private registries',
          body: 'Store credentials for Docker Hub, GHCR, Quay, GitLab, or private OCI v2 registries once, test connectivity in the UI, and inject them automatically on local and remote deploys.',
        },
        {
          title: 'Single-owner security model',
          body: 'One owner account protected by Argon2id, database-backed online sessions with instant kick-off, AES-GCM encryption at rest, and built-in same-origin CSRF protection.',
        },
      ],
      compareTitle: 'Where Lane fits',
      compareCols: ['Capability', 'SSH & scripts', 'Lane', 'Heavy PaaS'],
      compareRows: [
        ['Footprint', 'Minimal', 'Single Go binary + SQLite', 'Multi-container stack'],
        ['Docker Compose & Kubernetes', 'Manual per host', 'Unified in one UI', 'Usually one or complex'],
        ['Cross-host networking', 'Open SSH / VPN', 'Outbound HTTP/HTTPS poll', 'Inbound agent / SSH keys'],
        ['Config format', 'Native YAML', 'Native YAML, zero lock-in', 'Custom abstractions'],
        ['Live logs & container Bash', 'Terminal hopping', 'Built into browser UI', 'Varies'],
      ],
      startTitle: 'Up and running in under a minute',
      startDesc: 'Start the control plane locally or on a VPS, then attach additional Docker or Kubernetes nodes whenever you need them.',
      startTabs: [
        {
          id: 'server',
          label: 'Server (Docker)',
          summary: 'Starts Lane on port 8080 with SQLite persistence and auto-enables local Docker when docker.sock is mounted.',
          code: `docker run -d \\
  --name lane \\
  --restart unless-stopped \\
  -p 8080:80 \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest`,
        },
        {
          id: 'docker-agent',
          label: 'Remote Docker',
          summary: 'Create a target in Lane to get your token, then run the same image in -agent mode on the remote Docker host.',
          code: `docker run -d \\
  --name lane-agent \\
  --restart unless-stopped \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest \\
  -agent`,
        },
        {
          id: 'k8s-agent',
          label: 'Remote Kubernetes',
          summary: 'Copy the pre-filled manifest from Targets → Install cmd, or verify connectivity first with -agent -check.',
          code: `# Verify token, TLS, and runtime capabilities before deploying
docker run --rm \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  ghcr.io/hstarorg/lane:latest \\
  -agent -check`,
        },
      ] as StartTab[],
      closingTitle: 'Read the docs or inspect the source',
      closingDesc: 'Lane is open source under the MIT License and ships multi-arch images for linux/amd64 and linux/arm64.',
      closingDocs: 'Read Documentation',
      closingSecurity: 'Security & Reverse Proxy',
    }
  }

  return {
    heroTitle: '一个单二进制，统一部署 Docker Compose 与 Kubernetes。',
    heroDesc:
      'Lane 是面向个人开发者的轻量级自托管部署平台。用原生 YAML 管理本机与跨机节点，内置实时日志、容器终端与免开端口的反向 Agent。',
    primaryCta: '快速开始',
    primaryHref: '/guide/quick-start',
    secondaryCta: 'GitHub',
    docsHref: '/guide/quick-start',
    agentHref: '/guide/remote-agent',
    securityHref: '/guide/security',
    copyLabel: '复制',
    copiedLabel: '已复制',
    heroCmd:
      'docker run -d --name lane --restart unless-stopped -p 8080:80 -v /var/lib/lane:/var/lib/lane -v /var/run/docker.sock:/var/run/docker.sock ghcr.io/hstarorg/lane:latest',
    screens: [
      {
        id: 'overview',
        label: '总览',
        src: '/images/overview.png',
        alt: 'Lane 首页概览',
        caption: '在一个克制的视图里掌握所有项目状态、在线目标数量与近期发布记录。',
      },
      {
        id: 'edit',
        label: '编排编辑',
        src: '/images/edit.png',
        alt: 'Lane Compose 与 Kubernetes 编排编辑器',
        caption: '直接编辑原生 compose.yaml 或多文档 manifest.yaml，配合 .env 与 Kubernetes 加密机密。',
      },
      {
        id: 'deploy',
        label: '实时部署',
        src: '/images/deploy.png',
        alt: 'Lane 5 步实时部署进度与历史',
        caption: '实时追踪 5 步部署日志，支持运行中取消发布，或将历史配置快照恢复到编辑器。',
      },
      {
        id: 'targets',
        label: '目标节点',
        src: '/images/targets.png',
        alt: 'Lane 本地与远程部署目标管理',
        caption: '一键生成远程 Docker 或 Kubernetes 接入命令，随时查看节点状态或重置 Agent 密钥。',
      },
      {
        id: 'bash',
        label: '容器终端',
        src: '/images/bash.png',
        alt: 'Lane 浏览器内置容器 Bash 终端',
        caption: '在浏览器中直接打开任意运行中容器或 Pod 的交互式 PTY 终端，远程 Agent 节点同样可用。',
      },
    ] as ScreenItem[],
    archTitle: '远程节点无需开放任何入站端口',
    archDesc:
      '服务端与远程 Agent 共享同一个单二进制与镜像。目标机通过标准 HTTP/HTTPS 长轮询主动连回服务端，内网主机、NAT VPS 与远程集群都无需暴露 SSH 或 Docker 端口。',
    archPoints: [
      {
        title: '同一镜像，两种角色',
        body: '给同一份镜像加上 -agent 和自包含 Token 即可接入，无需额外部署复杂组件，也无需为反向代理专门配置 WebSocket。',
      },
      {
        title: '本地目标自动启用',
        body: '挂载 /var/run/docker.sock 或将 Lane 部署在 Kubernetes 集群内时，内置本地目标自动注册，开箱即用。',
      },
    ],
    svgServer: 'Lane 服务端',
    svgServerSub: '单二进制 · SQLite / PostgreSQL',
    svgOutbound: '出站 HTTP/HTTPS 长轮询',
    svgNoPorts: '目标机零入站端口',
    svgDocker: '远程 Docker 主机',
    svgDockerSub: 'lane -agent · Docker Compose',
    svgK8s: '远程 Kubernetes 集群',
    svgK8sSub: 'lane -agent · Server-Side Apply',
    featuresTitle: '够用就好，不制造额外负担',
    features: [
      {
        title: '原生 YAML，零平台锁定',
        body: '保留标准 compose.yaml 与 Kubernetes manifest.yaml。Lane 负责变量渲染、私有仓库凭据注入，并直接调用 docker compose 或 kubectl Server-Side Apply。',
      },
      {
        title: '内置完整实时运维能力',
        body: '容器与 Pod 状态自动校准、敏感信息自动脱敏的实时日志流、一键启停重启与清理，以及浏览器内置 PTY 容器终端。',
      },
      {
        title: '私有镜像仓库统一管理',
        body: '在设置页集中管理 Docker Hub、GHCR、Quay、GitLab 或自建 OCI v2 仓库凭据，支持连通性测试与本地/远程自动注入。',
      },
      {
        title: '面向个人开发者的极简安全',
        body: '单一主人账号、Argon2id 密码哈希、数据库在线会话实时可视与即时踢下线、AES-GCM 静态加密，以及内置同源 CSRF 保护。',
      },
    ],
    compareTitle: 'Lane 适合什么场景',
    compareCols: ['对比项', '手工 SSH / 脚本', 'Lane', '重型 PaaS 平台'],
    compareRows: [
      ['部署体积', '极小', '单个 Go 二进制 + SQLite', '多容器组件栈'],
      ['Compose 与 K8s', '逐台手工维护', '同一套界面统一管理', '通常偏单一或配置繁重'],
      ['跨机网络要求', '开放 SSH / 组 VPN', '纯出站 HTTP/HTTPS 长轮询', '入站端口或托管 SSH 密钥'],
      ['配置格式', '原生 YAML', '原生 YAML，无锁定', '自有抽象或模板体系'],
      ['日志与容器终端', '反复切终端', '浏览器内直接查看与进入 Bash', '视平台而定'],
    ],
    startTitle: '一分钟内启动并接入节点',
    startDesc: '先在本机或 VPS 上跑起服务端，后续按需接入更多 Docker 主机或 Kubernetes 集群。',
    startTabs: [
      {
        id: 'server',
        label: '启动服务端',
        summary: '在 8080 端口启动 Lane，默认使用 SQLite 持久化；挂载 docker.sock 后自动启用本地 Docker 目标。',
        code: `docker run -d \\
  --name lane \\
  --restart unless-stopped \\
  -p 8080:80 \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest`,
      },
      {
        id: 'docker-agent',
        label: '接入远程 Docker',
        summary: '在 Targets 页面新建目标获取 Token，然后在目标主机使用同一镜像的 -agent 模式启动即可。',
        code: `docker run -d \\
  --name lane-agent \\
  --restart unless-stopped \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest \\
  -agent`,
      },
      {
        id: 'k8s-agent',
        label: '接入远程 K8s / 自检',
        summary: '可在 Targets → Install cmd 一键复制已填好 Token 的 K8s 清单，也可先用 -agent -check 自检连通性。',
        code: `# 部署前做一次 Token、TLS 与运行时能力自检
docker run --rm \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  ghcr.io/hstarorg/lane:latest \\
  -agent -check`,
      },
    ] as StartTab[],
    closingTitle: '查看完整文档或浏览源码',
    closingDesc: 'Lane 基于 MIT 协议开源，提供 linux/amd64 与 linux/arm64 多架构容器镜像。',
    closingDocs: '阅读完整文档',
    closingSecurity: '安全与反代配置',
  }
})

const activeScreenId = ref('overview')
const activeScreen = computed(
  () =>
    copy.value.screens.find((s) => s.id === activeScreenId.value) ??
    copy.value.screens[0],
)

const activeStartId = ref('server')
const activeStart = computed(
  () =>
    copy.value.startTabs.find((t) => t.id === activeStartId.value) ??
    copy.value.startTabs[0],
)

const copiedKey = ref<string | null>(null)
async function copyText(key: string, text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copiedKey.value = key
    setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = null
    }, 1800)
  } catch {
    // Fallback ignored when clipboard API is unavailable.
  }
}
</script>

<template>
  <div class="lane-home">
    <!-- Hero -->
    <section class="lane-section lane-hero">
      <div class="lane-container">
        <div class="lane-hero-copy">
          <h1 class="lane-h1">{{ copy.heroTitle }}</h1>
          <p class="lane-lead">{{ copy.heroDesc }}</p>
          <div class="lane-actions">
            <a :href="copy.primaryHref" class="lane-btn lane-btn-primary">
              {{ copy.primaryCta }}
            </a>
            <a
              href="https://github.com/hstarorg/Lane"
              target="_blank"
              rel="noreferrer"
              class="lane-btn lane-btn-secondary"
            >
              {{ copy.secondaryCta }}
            </a>
          </div>
          <div class="lane-cmd-bar">
            <span class="lane-cmd-prompt" aria-hidden="true">$</span>
            <code class="lane-cmd-text">{{ copy.heroCmd }}</code>
            <button
              type="button"
              class="lane-copy-btn"
              @click="copyText('hero', copy.heroCmd)"
            >
              {{ copiedKey === 'hero' ? copy.copiedLabel : copy.copyLabel }}
            </button>
          </div>
        </div>

        <!-- Real product gallery -->
        <div class="lane-gallery">
          <div class="lane-gallery-bar">
            <div class="lane-tabs" role="tablist">
              <button
                v-for="item in copy.screens"
                :key="item.id"
                type="button"
                role="tab"
                :aria-selected="activeScreen.id === item.id"
                :class="['lane-tab', { active: activeScreen.id === item.id }]"
                @click="activeScreenId = item.id"
              >
                {{ item.label }}
              </button>
            </div>
            <p class="lane-gallery-caption">{{ activeScreen.caption }}</p>
          </div>
          <div class="lane-frame">
            <img
              :src="activeScreen.src"
              :alt="activeScreen.alt"
              loading="eager"
              decoding="async"
            />
          </div>
        </div>
      </div>
    </section>

    <!-- Architecture -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.archTitle }}</h2>
          <p class="lane-sub">{{ copy.archDesc }}</p>
        </div>

        <div class="lane-diagram-wrap">
          <svg
            class="lane-diagram"
            viewBox="0 0 880 230"
            role="img"
            :aria-label="copy.archTitle"
          >
            <defs>
              <marker
                id="lane-arrow"
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6"
                markerHeight="6"
                orient="auto"
              >
                <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="currentColor" />
              </marker>
            </defs>

            <!-- Server box -->
            <rect
              x="24"
              y="55"
              width="250"
              height="120"
              rx="10"
              class="svg-node svg-node-primary"
            />
            <circle cx="48" cy="84" r="4.5" class="svg-dot" />
            <text x="62" y="89" class="svg-title">{{ copy.svgServer }}</text>
            <text x="48" y="116" class="svg-sub">{{ copy.svgServerSub }}</text>
            <text x="48" y="148" class="svg-mono">HTTP / HTTPS :80 · :443</text>

            <!-- Outbound arrows (right -> left) -->
            <g class="svg-accent">
              <path
                d="M 596 68 C 470 68, 415 98, 284 102"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-dasharray="5 5"
                marker-end="url(#lane-arrow)"
              />
              <path
                d="M 596 164 C 470 164, 415 134, 284 130"
                fill="none"
                stroke="currentColor"
                stroke-width="2"
                stroke-dasharray="5 5"
                marker-end="url(#lane-arrow)"
              />
            </g>

            <!-- Center label -->
            <rect
              x="346"
              y="90"
              width="196"
              height="52"
              rx="8"
              class="svg-pill"
            />
            <text x="444" y="112" text-anchor="middle" class="svg-pill-title">
              {{ copy.svgOutbound }}
            </text>
            <text x="444" y="131" text-anchor="middle" class="svg-pill-sub">
              {{ copy.svgNoPorts }}
            </text>

            <!-- Remote Docker -->
            <rect
              x="604"
              y="26"
              width="252"
              height="82"
              rx="10"
              class="svg-node"
            />
            <circle cx="628" cy="54" r="4.5" class="svg-dot" />
            <text x="642" y="59" class="svg-title">{{ copy.svgDocker }}</text>
            <text x="628" y="86" class="svg-sub">{{ copy.svgDockerSub }}</text>

            <!-- Remote K8s -->
            <rect
              x="604"
              y="124"
              width="252"
              height="82"
              rx="10"
              class="svg-node"
            />
            <circle cx="628" cy="152" r="4.5" class="svg-dot" />
            <text x="642" y="157" class="svg-title">{{ copy.svgK8s }}</text>
            <text x="628" y="184" class="svg-sub">{{ copy.svgK8sSub }}</text>
          </svg>
        </div>

        <div class="lane-two-col">
          <div v-for="pt in copy.archPoints" :key="pt.title" class="lane-point">
            <h3 class="lane-h3">{{ pt.title }}</h3>
            <p class="lane-body">{{ pt.body }}</p>
          </div>
        </div>
      </div>
    </section>

    <!-- Core Capabilities -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.featuresTitle }}</h2>
        </div>
        <div class="lane-feature-grid">
          <article
            v-for="feat in copy.features"
            :key="feat.title"
            class="lane-feature-cell"
          >
            <h3 class="lane-h3">{{ feat.title }}</h3>
            <p class="lane-body">{{ feat.body }}</p>
          </article>
        </div>
      </div>
    </section>

    <!-- Comparison -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.compareTitle }}</h2>
        </div>
        <div class="lane-table-wrap">
          <table class="lane-table">
            <thead>
              <tr>
                <th
                  v-for="(col, idx) in copy.compareCols"
                  :key="col"
                  :class="{ 'is-lane': idx === 2 }"
                >
                  {{ col }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in copy.compareRows" :key="row[0]">
                <td
                  v-for="(cell, idx) in row"
                  :key="idx"
                  :class="{
                    'is-key': idx === 0,
                    'is-lane': idx === 2,
                  }"
                >
                  {{ cell }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Quick Start -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.startTitle }}</h2>
          <p class="lane-sub">{{ copy.startDesc }}</p>
        </div>

        <div class="lane-tabs lane-start-tabs" role="tablist">
          <button
            v-for="tab in copy.startTabs"
            :key="tab.id"
            type="button"
            role="tab"
            :aria-selected="activeStart.id === tab.id"
            :class="['lane-tab', { active: activeStart.id === tab.id }]"
            @click="activeStartId = tab.id"
          >
            {{ tab.label }}
          </button>
        </div>

        <p class="lane-start-summary">{{ activeStart.summary }}</p>

        <div class="lane-code-block">
          <button
            type="button"
            class="lane-copy-btn lane-code-copy"
            @click="copyText(activeStart.id, activeStart.code)"
          >
            {{ copiedKey === activeStart.id ? copy.copiedLabel : copy.copyLabel }}
          </button>
          <pre><code>{{ activeStart.code }}</code></pre>
        </div>

        <div class="lane-closing">
          <div>
            <h3 class="lane-h3">{{ copy.closingTitle }}</h3>
            <p class="lane-body">{{ copy.closingDesc }}</p>
          </div>
          <div class="lane-actions">
            <a :href="copy.docsHref" class="lane-btn lane-btn-primary">
              {{ copy.closingDocs }}
            </a>
            <a :href="copy.securityHref" class="lane-btn lane-btn-secondary">
              {{ copy.closingSecurity }}
            </a>
          </div>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.lane-home {
  color: var(--lane-ink);
}

.lane-container {
  max-width: 1120px;
  margin: 0 auto;
  padding: 0 24px;
}

.lane-section {
  padding: 72px 0;
}

.lane-section-rule {
  border-top: 1px solid var(--lane-border);
}

.lane-hero {
  padding-top: 64px;
  padding-bottom: 84px;
}

.lane-hero-copy {
  max-width: 720px;
}

.lane-h1 {
  margin: 0;
  font-size: clamp(2rem, 4.2vw, 3.25rem);
  line-height: 1.12;
  font-weight: 650;
  letter-spacing: -0.03em;
  color: var(--lane-ink);
}

.lane-lead {
  margin: 20px 0 0;
  font-size: 1.075rem;
  line-height: 1.7;
  color: var(--lane-muted);
  max-width: 64ch;
}

.lane-actions {
  margin-top: 28px;
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.lane-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 40px;
  padding: 0 18px;
  border-radius: 8px;
  font-size: 0.925rem;
  font-weight: 500;
  text-decoration: none;
  transition: opacity 0.15s ease, background-color 0.15s ease;
}

.lane-btn-primary {
  background: var(--lane-btn-bg);
  color: var(--lane-btn-fg);
}

.lane-btn-primary:hover {
  opacity: 0.88;
}

.lane-btn-secondary {
  border: 1px solid var(--lane-border);
  background: transparent;
  color: var(--lane-ink);
}

.lane-btn-secondary:hover {
  background: var(--lane-surface);
}

.lane-cmd-bar {
  margin-top: 24px;
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--lane-code-bg);
  color: var(--lane-code-fg);
  border: 1px solid var(--lane-border);
  border-radius: 10px;
  padding: 10px 12px 10px 14px;
}

.lane-cmd-prompt {
  color: var(--lane-accent);
  font-family: var(--vp-font-family-mono);
  font-size: 0.85rem;
  user-select: none;
  flex-shrink: 0;
}

.lane-cmd-text {
  font-family: var(--vp-font-family-mono);
  font-size: 0.82rem;
  white-space: nowrap;
  overflow-x: auto;
  flex: 1;
  scrollbar-width: none;
}

.lane-cmd-text::-webkit-scrollbar {
  display: none;
}

.lane-copy-btn {
  flex-shrink: 0;
  height: 28px;
  padding: 0 10px;
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(255, 255, 255, 0.06);
  color: var(--lane-code-fg);
  font-size: 0.78rem;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.15s ease;
}

.lane-copy-btn:hover {
  background: rgba(255, 255, 255, 0.14);
}

/* Gallery */
.lane-gallery {
  margin-top: 48px;
}

.lane-gallery-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
}

.lane-tabs {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
  padding: 4px;
  border-radius: 9px;
  background: var(--lane-surface);
  border: 1px solid var(--lane-border);
}

.lane-tab {
  height: 32px;
  padding: 0 13px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--lane-muted);
  font-size: 0.85rem;
  font-weight: 500;
  cursor: pointer;
  transition: color 0.15s ease, background-color 0.15s ease;
}

.lane-tab:hover {
  color: var(--lane-ink);
}

.lane-tab.active {
  background: var(--vp-c-bg);
  color: var(--lane-ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.07);
}

.lane-gallery-caption {
  margin: 0;
  font-size: 0.88rem;
  color: var(--lane-muted);
}

.lane-frame {
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid var(--lane-border);
  background: var(--lane-surface);
}

.lane-frame img {
  display: block;
  width: 100%;
  height: auto;
}

/* Headings */
.lane-section-head {
  max-width: 680px;
  margin-bottom: 36px;
}

.lane-h2 {
  margin: 0;
  font-size: clamp(1.5rem, 2.8vw, 2rem);
  line-height: 1.22;
  font-weight: 620;
  letter-spacing: -0.025em;
  color: var(--lane-ink);
}

.lane-sub {
  margin: 12px 0 0;
  font-size: 0.98rem;
  line-height: 1.7;
  color: var(--lane-muted);
}

.lane-h3 {
  margin: 0;
  font-size: 1.02rem;
  font-weight: 600;
  letter-spacing: -0.015em;
  color: var(--lane-ink);
}

.lane-body {
  margin: 8px 0 0;
  font-size: 0.925rem;
  line-height: 1.68;
  color: var(--lane-muted);
}

/* Diagram */
.lane-diagram-wrap {
  border: 1px solid var(--lane-border);
  border-radius: 12px;
  background: var(--lane-surface);
  padding: 20px 16px;
  overflow-x: auto;
}

.lane-diagram {
  display: block;
  width: 100%;
  min-width: 640px;
  height: auto;
}

.svg-node {
  fill: var(--vp-c-bg);
  stroke: var(--lane-border);
  stroke-width: 1.2;
}

.svg-node-primary {
  stroke: var(--lane-accent);
  stroke-width: 1.5;
}

.svg-dot {
  fill: var(--lane-accent);
}

.svg-title {
  fill: var(--lane-ink);
  font-size: 14px;
  font-weight: 600;
  font-family: var(--vp-font-family-base);
}

.svg-sub {
  fill: var(--lane-muted);
  font-size: 12px;
  font-family: var(--vp-font-family-base);
}

.svg-mono {
  fill: var(--lane-subtle);
  font-size: 11.5px;
  font-family: var(--vp-font-family-mono);
}

.svg-accent {
  color: var(--lane-accent);
}

.svg-pill {
  fill: var(--vp-c-bg);
  stroke: var(--lane-border);
  stroke-width: 1;
}

.svg-pill-title {
  fill: var(--lane-ink);
  font-size: 12px;
  font-weight: 600;
  font-family: var(--vp-font-family-base);
}

.svg-pill-sub {
  fill: var(--lane-accent);
  font-size: 11px;
  font-weight: 500;
  font-family: var(--vp-font-family-base);
}

.lane-two-col {
  margin-top: 28px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 28px 48px;
}

/* Editorial 2x2 capability grid */
.lane-feature-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-top: 1px solid var(--lane-border);
}

.lane-feature-cell {
  padding: 28px 32px 28px 0;
  border-bottom: 1px solid var(--lane-border);
}

.lane-feature-cell:nth-child(2n) {
  padding-left: 32px;
  padding-right: 0;
  border-left: 1px solid var(--lane-border);
}

/* Comparison table */
.lane-table-wrap {
  overflow-x: auto;
}

.lane-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.92rem;
}

.lane-table th,
.lane-table td {
  padding: 14px 16px;
  text-align: left;
  border-bottom: 1px solid var(--lane-border);
}

.lane-table th {
  font-weight: 600;
  color: var(--lane-ink);
  font-size: 0.86rem;
}

.lane-table td {
  color: var(--lane-muted);
}

.lane-table td.is-key {
  color: var(--lane-ink);
  font-weight: 500;
}

.lane-table .is-lane {
  background: var(--lane-accent-soft);
  color: var(--lane-ink);
  font-weight: 500;
}

/* Quick Start */
.lane-start-tabs {
  margin-bottom: 14px;
}

.lane-start-summary {
  margin: 0 0 14px;
  font-size: 0.92rem;
  color: var(--lane-muted);
}

.lane-code-block {
  position: relative;
  background: var(--lane-code-bg);
  color: var(--lane-code-fg);
  border: 1px solid var(--lane-border);
  border-radius: 10px;
  padding: 18px 20px;
  overflow-x: auto;
}

.lane-code-block pre {
  margin: 0;
  font-family: var(--vp-font-family-mono);
  font-size: 0.84rem;
  line-height: 1.65;
}

.lane-code-copy {
  position: absolute;
  top: 12px;
  right: 12px;
}

.lane-closing {
  margin-top: 44px;
  padding-top: 32px;
  border-top: 1px solid var(--lane-border);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 20px;
}

.lane-closing .lane-actions {
  margin-top: 0;
}

@media (max-width: 768px) {
  .lane-section {
    padding: 52px 0;
  }

  .lane-hero {
    padding-top: 40px;
    padding-bottom: 56px;
  }

  .lane-two-col,
  .lane-feature-grid {
    grid-template-columns: 1fr;
  }

  .lane-feature-cell,
  .lane-feature-cell:nth-child(2n) {
    padding: 22px 0;
    border-left: 0;
  }
}
</style>
