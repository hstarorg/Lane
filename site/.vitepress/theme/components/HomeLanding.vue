<script setup lang="ts">
import { computed, ref } from 'vue'
import { useData } from 'vitepress'

const { lang } = useData()
const isEn = computed(() => lang.value.startsWith('en'))

interface ScreenItem {
  id: string
  label: string
  path: string
  src: string
  alt: string
  caption: string
  isVideo?: boolean
  poster?: string
}

interface StartTab {
  id: string
  step: string
  label: string
  filename: string
  summary: string
  code: string
}

const copy = computed(() => {
  if (isEn.value) {
    return {
      pill: 'Source-available (MITNC-1.1) · Single binary for linux/amd64 & arm64',
      heroTitle: 'One binary to deploy Docker Compose and Kubernetes.',
      heroDesc:
        'A lightweight self-hosted deployment platform for solo developers. Keep native YAML, stream 5-step deploy logs, open container Bash in the browser, and connect remote nodes with zero inbound ports.',
      primaryCta: 'Quick Start',
      primaryHref: '/en/guide/quick-start',
      secondaryCta: 'View on GitHub',
      docsHref: '/en/guide/quick-start',
      agentHref: '/en/guide/remote-agent',
      securityHref: '/en/guide/security',
      copyLabel: 'Copy',
      copiedLabel: 'Copied',
      heroCmd:
        'docker run -d --name lane --restart unless-stopped -p 8080:80 -v /var/lib/lane:/var/lib/lane -v /var/run/docker.sock:/var/run/docker.sock ghcr.io/hstarorg/lane:latest',
      heroFacts: [
        'SQLite out of the box, PostgreSQL ready',
        'Zero inbound ports on remote nodes',
        'MITNC-1.1 (Source-Available)',
      ],
      screens: [
        {
          id: 'overview',
          label: 'Overview',
          path: 'lane.hstar.org/projects',
          src: '/images/overview.webp',
          alt: 'Lane workspace overview',
          caption: 'Track running projects, online target health, and recent releases in one clear dashboard.',
        },
        {
          id: 'demo',
          label: 'Live Demo (20s)',
          path: 'lane.hstar.org/projects · live walkthrough',
          src: '/images/demo.webm',
          poster: '/images/overview.webp',
          alt: 'Lane 20-second workflow demo',
          caption: 'Unedited 20-second recording: create a Compose project, deploy with 5-step live logs, and open container Bash.',
          isVideo: true,
        },
        {
          id: 'edit',
          label: 'Editor',
          path: 'lane.hstar.org/projects/prj-api',
          src: '/images/edit.webp',
          alt: 'Lane Compose and Kubernetes manifest editor',
          caption: 'Write standard compose.yaml or multi-document manifest.yaml alongside .env and encrypted Kubernetes secrets.',
        },
        {
          id: 'deploy',
          label: 'Deployments',
          path: 'lane.hstar.org/projects/prj-api#history',
          src: '/images/deploy.webp',
          alt: 'Lane 5-step live deployment progress',
          caption: 'Watch live 5-step deployment logs, cancel in-flight releases, or restore earlier manifest snapshots into the editor.',
        },
        {
          id: 'targets',
          label: 'Targets',
          path: 'lane.hstar.org/targets',
          src: '/images/targets.webp',
          alt: 'Lane remote and local deployment targets',
          caption: 'Add remote Docker hosts or Kubernetes clusters with one copy-ready command and rotate agent secrets anytime.',
        },
        {
          id: 'bash',
          label: 'Terminal',
          path: 'lane.hstar.org/projects/prj-api#terminal',
          src: '/images/bash.webp',
          alt: 'Lane interactive container Bash terminal',
          caption: 'Launch an interactive PTY Bash shell inside any running container or Pod—including over remote agents.',
        },
      ] as ScreenItem[],
      archTitle: 'Zero inbound ports on every remote node',
      archDesc:
        'Server and Agent ship in the same binary and image. Remote nodes dial out to your Lane server over plain HTTP/HTTPS long-polling—so NAT VPS hosts, home labs, and private clusters connect without opening SSH or Docker ports.',
      archPoints: [
        {
          title: 'Same image, two roles',
          body: 'Run the identical image with -agent and a self-contained token. No custom mesh VPN, SSH keys, or reverse-proxy WebSocket hacks required for agent polling.',
        },
        {
          title: 'Auto-detected local runtimes',
          body: 'Mount /var/run/docker.sock or deploy inside a Kubernetes cluster with a ServiceAccount and the built-in local target registers automatically.',
        },
      ],
      svgServer: 'Lane Server',
      svgServerSub: 'Single binary · SQLite / Postgres',
      svgFirewall: 'NAT / Firewall',
      svgOutbound: 'Outbound HTTP/HTTPS',
      svgNoPorts: '0 inbound ports',
      svgDocker: 'Remote Docker Host',
      svgDockerSub: 'lane -agent · Docker Compose',
      svgK8s: 'Remote Kubernetes',
      svgK8sSub: 'lane -agent · Server-Side Apply',
      svgOnline: 'Online',
      featuresTitle: 'Everything solo ops needs, nothing you have to babysit',
      featuresDesc:
        'Built around real deployment workflows instead of heavy enterprise abstractions.',
      feat1Title: 'Native YAML, zero platform lock-in',
      feat1Body:
        'Standard compose.yaml and multi-doc Kubernetes manifests. Lane renders variables, injects private registry credentials, and runs docker compose or kubectl Server-Side Apply directly.',
      feat2Title: '5-step live releases & built-in Bash',
      feat2Body:
        'Real-time step streaming, reconciled container/Pod health, secret-redacted live logs, instant start/restart/stop/down controls, and an interactive PTY terminal in your browser.',
      feat2Steps: ['Preflight', 'Prepare', 'Pull', 'Apply', 'Verify'],
      feat3Title: 'One-command remote Agent with preflight check',
      feat3Body:
        'Validate token decoding, custom CA certificates, and local Docker/kubectl capabilities with -agent -check before starting the long-running agent.',
      feat4Title: 'Single-owner security by default',
      feat4Body:
        'Sole owner account with Argon2id, database-backed online sessions with instant kick-off, AES-256-GCM encryption at rest, private OCI v2 registry management, and same-origin CSRF protection.',
      feat4Badges: ['Argon2id', 'AES-256-GCM', 'Instant Session Kick', 'Same-Origin CSRF', 'OCI v2 Registries'],
      compareTitle: 'Where Lane sits',
      compareDesc: 'Lighter than full-blown PaaS stacks, far smoother than hopping across SSH terminals.',
      compareCols: ['Dimension', 'Manual SSH & Scripts', 'Lane', 'Heavy PaaS'],
      compareRows: [
        ['Footprint', 'Minimal', '1 Go binary + SQLite', 'Multi-container stack'],
        ['Compose & Kubernetes', 'Separate scripts per host', 'Unified in one clean UI', 'Usually one or complex'],
        ['Cross-host network', 'Open SSH / VPN', 'Outbound HTTP/HTTPS poll', 'Inbound ports / SSH keys'],
        ['Config format', 'Native YAML', 'Native YAML, zero lock-in', 'Custom DSL / templates'],
        ['Logs & container Bash', 'Switch terminals', 'Built into browser UI', 'Varies by platform'],
      ],
      startTitle: 'From zero to deployed in 60 seconds',
      startDesc: 'Start the control plane with one command, then connect additional Docker or Kubernetes targets anytime.',
      startTabs: [
        {
          id: 'server',
          step: '1',
          label: 'Start Server',
          filename: 'docker-run.sh',
          summary: 'Starts Lane on port 8080 with SQLite persistence and auto-enables local Docker.',
          code: `docker run -d \\
  --name lane \\
  --restart unless-stopped \\
  -p 8080:80 \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest`,
        },
        {
          id: 'compose',
          step: '1b',
          label: 'Docker Compose',
          filename: 'compose.yaml',
          summary: 'Prefer Compose? Drop this file anywhere and run docker compose up -d.',
          code: `services:
  lane:
    image: ghcr.io/hstarorg/lane:latest
    restart: unless-stopped
    ports:
      - "8080:80"
    volumes:
      - /var/lib/lane:/var/lib/lane
      - /var/run/docker.sock:/var/run/docker.sock`,
        },
        {
          id: 'docker-agent',
          step: '2',
          label: 'Remote Docker',
          filename: 'remote-docker.sh',
          summary: 'Create a target in Lane to copy its token, then start the same image in -agent mode.',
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
          step: '3',
          label: 'Remote K8s / Check',
          filename: 'agent-check.sh',
          summary: 'Verify token, TLS, and runtime capabilities first, or paste the generated K8s manifest from Targets → Install cmd.',
          code: `docker run --rm \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest \\
  -agent -check`,
        },
      ] as StartTab[],
      closingTitle: 'Deploy cleaner, sleep easier.',
      closingDesc: 'Source-available under MITNC-1.1 (Anti-Capture). Multi-arch images published to GHCR on every release.',
      closingDocs: 'Read the Guide',
      closingSecurity: 'Security & Reverse Proxy',
    }
  }

  return {
    pill: '自托管源码可用（MITNC-1.1）· Go + React 单二进制 · linux/amd64 & arm64',
    heroTitle: '一个单二进制，统一部署 Docker Compose 与 Kubernetes。',
    heroDesc:
      '面向个人开发者的轻量级自托管部署平台。保留原生 YAML 无锁定，内置 5 步实时部署日志、浏览器容器终端，以及目标机零入站端口的反向 Agent。',
    primaryCta: '快速开始',
    primaryHref: '/guide/quick-start',
    secondaryCta: 'GitHub 源码',
    docsHref: '/guide/quick-start',
    agentHref: '/guide/remote-agent',
    securityHref: '/guide/security',
    copyLabel: '复制命令',
    copiedLabel: '已复制',
    heroCmd:
      'docker run -d --name lane --restart unless-stopped -p 8080:80 -v /var/lib/lane:/var/lib/lane -v /var/run/docker.sock:/var/run/docker.sock ghcr.io/hstarorg/lane:latest',
    heroFacts: [
      'SQLite 开箱即用，支持 PostgreSQL',
      '远程节点零入站端口',
      'MITNC-1.1 协议',
    ],
    screens: [
      {
        id: 'overview',
        label: '总览',
        path: 'lane.hstar.org/projects',
        src: '/images/overview.webp',
        alt: 'Lane 首页概览',
        caption: '在一个清爽的视图中掌握所有项目状态、在线目标节点数与近期发布记录。',
      },
      {
        id: 'demo',
        label: '实操演示 (20s)',
        path: 'lane.hstar.org/projects · 实机录屏',
        src: '/images/demo.webm',
        poster: '/images/overview.webp',
        alt: 'Lane 20 秒完整部署与终端实操演示',
        caption: '无剪辑 20 秒实机录屏：新建 Compose 项目、5 步实时部署、查看容器日志并直接打开交互式 Bash。',
        isVideo: true,
      },
      {
        id: 'edit',
        label: '编排编辑',
        path: 'lane.hstar.org/projects/prj-api',
        src: '/images/edit.webp',
        alt: 'Lane Compose 与 Kubernetes 编排编辑器',
        caption: '直接编写原生 compose.yaml 或多文档 manifest.yaml，配合 .env 与 Kubernetes 加密机密。',
      },
      {
        id: 'deploy',
        label: '实时部署',
        path: 'lane.hstar.org/projects/prj-api#history',
        src: '/images/deploy.webp',
        alt: 'Lane 5 步实时部署进度与历史',
        caption: '实时追踪 5 步部署日志，支持运行中取消发布，或将任意历史配置快照恢复到编辑器。',
      },
      {
        id: 'targets',
        label: '目标节点',
        path: 'lane.hstar.org/targets',
        src: '/images/targets.webp',
        alt: 'Lane 本地与远程部署目标管理',
        caption: '一键生成远程 Docker 或 Kubernetes 接入命令，随时查看节点硬件状态或重置密钥。',
      },
      {
        id: 'bash',
        label: '容器终端',
        path: 'lane.hstar.org/projects/prj-api#terminal',
        src: '/images/bash.webp',
        alt: 'Lane 浏览器内置容器 Bash 终端',
        caption: '在浏览器中直接打开任意运行中容器或 Pod 的交互式 PTY 终端，远程 Agent 节点同样流畅可用。',
      },
    ] as ScreenItem[],
    archTitle: '远程主机无需开放任何入站端口',
    archDesc:
      '服务端与远程 Agent 共享同一个单二进制与镜像。目标机通过纯出站 HTTP/HTTPS 长轮询主动连回服务端，内网主机、NAT VPS 与远程集群都无需暴露 SSH 或 Docker 端口。',
    archPoints: [
      {
        title: '同一镜像，两种角色',
        body: '给同一份镜像加上 -agent 和自包含 Token 即可上线，无需组网 VPN、托管 SSH 私钥，也无需为 Agent 专门折腾反代 WebSocket。',
      },
      {
        title: '本地目标自动启用',
        body: '挂载 /var/run/docker.sock 或将 Lane 部署在 Kubernetes 集群内时，内置本地目标自动注册，零配置开箱即用。',
      },
    ],
    svgServer: 'Lane 服务端',
    svgServerSub: '单二进制 · SQLite / PostgreSQL',
    svgFirewall: 'NAT / 防火墙',
    svgOutbound: '出站 HTTP/HTTPS 长轮询',
    svgNoPorts: '目标机 0 入站端口',
    svgDocker: '远程 Docker 主机',
    svgDockerSub: 'lane -agent · Docker Compose',
    svgK8s: '远程 Kubernetes 集群',
    svgK8sSub: 'lane -agent · Server-Side Apply',
    svgOnline: 'Online',
    featuresTitle: '把个人运维真正高频的事做到顺手',
    featuresDesc: '砍掉多租户与繁琐平台抽象，聚焦每一次编写、发布、排障与安全边界。',
    feat1Title: '原生 YAML，零平台锁定',
    feat1Body:
      '保留标准 compose.yaml 与多文档 Kubernetes manifest.yaml。Lane 负责变量渲染与私有镜像仓库凭据注入，直接执行 docker compose 或 kubectl Server-Side Apply。',
    feat2Title: '5 步实时发布与内置容器终端',
    feat2Body:
      '逐步骤实时流式日志、容器与 Pod 状态自动校准、敏感信息自动脱敏日志流、一键启停重启清理，以及浏览器内置 PTY 容器 Bash。',
    feat2Steps: ['Preflight', 'Prepare', 'Pull', 'Apply', 'Verify'],
    feat3Title: '一条命令接入远程 Agent 与上线自检',
    feat3Body:
      '支持在部署前用 -agent -check 一次性校验 Token、自定义 CA 证书、网络连通性与本机 Docker / kubectl 运行时能力。',
    feat4Title: '默认拉满的单人安全底座',
    feat4Body:
      '单一主人账号与 Argon2id 哈希、数据库在线会话实时可视与一键踢线、AES-256-GCM 静态加密、OCI v2 私有仓库凭据管理与同源 CSRF 守卫。',
    feat4Badges: ['Argon2id', 'AES-256-GCM', '在线会话即时踢线', '同源 CSRF 守卫', 'OCI v2 仓库'],
    compareTitle: 'Lane 的清晰定位',
    compareDesc: '比传统重型 PaaS 轻一个数量级，比来回切 SSH 终端高效得多。',
    compareCols: ['对比维度', '手工 SSH / 脚本', 'Lane', '重型 PaaS 平台'],
    compareRows: [
      ['部署体积', '极小', '1 个 Go 二进制 + SQLite', '多容器重型组件栈'],
      ['Compose 与 K8s', '各台主机独立维护', '同一界面统一管理', '通常偏单一或配置繁重'],
      ['跨机网络前提', '开放 SSH / 组 VPN', '纯出站 HTTP/HTTPS 长轮询', '入站端口或托管 SSH 私钥'],
      ['配置格式', '原生 YAML', '原生 YAML，零锁定', '自有 DSL 或模板体系'],
      ['日志与容器终端', '反复切换终端窗口', '浏览器内实时查看与 Bash', '视平台能力而定'],
    ],
    startTitle: '一分钟内启动服务端并接入节点',
    startDesc: '先跑起控制面管理本机容器，后续随时按需接入更多远程 Docker 主机或 K8s 集群。',
    startTabs: [
      {
        id: 'server',
        step: '1',
        label: 'Docker Run',
        filename: 'docker-run.sh',
        summary: '在 8080 端口启动 Lane，默认 SQLite 持久化，挂载 docker.sock 自动启用本机 Docker 目标。',
        code: `docker run -d \\
  --name lane \\
  --restart unless-stopped \\
  -p 8080:80 \\
  -v /var/lib/lane:/var/lib/lane \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest`,
      },
      {
        id: 'compose',
        step: '1b',
        label: 'Docker Compose',
        filename: 'compose.yaml',
        summary: '习惯 Compose 管理？保存后执行 docker compose up -d 即可启动。',
        code: `services:
  lane:
    image: ghcr.io/hstarorg/lane:latest
    restart: unless-stopped
    ports:
      - "8080:80"
    volumes:
      - /var/lib/lane:/var/lib/lane
      - /var/run/docker.sock:/var/run/docker.sock`,
      },
      {
        id: 'docker-agent',
        step: '2',
        label: '远程 Docker',
        filename: 'remote-docker.sh',
        summary: '在 Targets 页面新建目标复制 Token，在目标机以 -agent 模式启动同一镜像。',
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
        step: '3',
        label: '远程 K8s / 自检',
        filename: 'agent-check.sh',
        summary: '部署前先跑一次 -agent -check 校验连通性与运行时，或直接从 Targets → Install cmd 复制 K8s 清单。',
        code: `docker run --rm \\
  -e LANE_AGENT_TOKEN='<TOKEN>' \\
  -v /var/run/docker.sock:/var/run/docker.sock \\
  ghcr.io/hstarorg/lane:latest \\
  -agent -check`,
      },
    ] as StartTab[],
    closingTitle: '轻量上线，少一点折腾。',
    closingDesc: '采用 MITNC-1.1（Source-Available / Anti-Capture）协议发布，每次发版自动构建 linux/amd64 与 linux/arm64 多架构镜像至 GHCR。',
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
    // Ignore when clipboard API is unavailable.
  }
}
</script>

<template>
  <div class="lane-home">
    <!-- Hero with subtle architectural grid + teal atmosphere -->
    <section class="lane-hero">
      <div class="lane-hero-bg" aria-hidden="true" />
      <div class="lane-container lane-hero-inner">
        <div class="lane-hero-copy">
          <div class="lane-pill">
            <span class="lane-pulse" aria-hidden="true" />
            <span>{{ copy.pill }}</span>
          </div>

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
              <svg class="lane-icon" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                <path d="M12 2C6.48 2 2 6.58 2 12.26c0 4.53 2.87 8.37 6.84 9.73.5.09.68-.22.68-.49 0-.24-.01-.88-.01-1.73-2.78.62-3.37-1.37-3.37-1.37-.45-1.18-1.11-1.5-1.11-1.5-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.9 1.57 2.36 1.12 2.94.86.09-.67.35-1.12.63-1.38-2.22-.26-4.56-1.14-4.56-5.08 0-1.12.39-2.03 1.03-2.75-.1-.26-.45-1.3.1-2.71 0 0 .84-.28 2.75 1.05A9.36 9.36 0 0 1 12 6.84c.85 0 1.71.12 2.51.35 1.91-1.33 2.75-1.05 2.75-1.05.55 1.41.2 2.45.1 2.71.64.72 1.03 1.63 1.03 2.75 0 3.95-2.34 4.82-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.59.69.49A10.02 10.02 0 0 0 22 12.26C22 6.58 17.52 2 12 2z" />
              </svg>
              <span>{{ copy.secondaryCta }}</span>
            </a>
          </div>

          <div class="lane-cmd-shell">
            <div class="lane-cmd-line">
              <span class="lane-cmd-prompt" aria-hidden="true">$</span>
              <code class="lane-cmd-text">{{ copy.heroCmd }}</code>
              <button
                type="button"
                class="lane-copy-btn"
                :class="{ copied: copiedKey === 'hero' }"
                @click="copyText('hero', copy.heroCmd)"
              >
                {{ copiedKey === 'hero' ? copy.copiedLabel : copy.copyLabel }}
              </button>
            </div>
            <div class="lane-facts">
              <span v-for="fact in copy.heroFacts" :key="fact" class="lane-fact">
                <svg class="lane-check" viewBox="0 0 16 16" fill="none" aria-hidden="true">
                  <path d="M3.5 8.5 6.5 11.5 12.5 4.5" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
                {{ fact }}
              </span>
            </div>
          </div>
        </div>

        <!-- Crafted interactive product window -->
        <div class="lane-showcase">
          <div class="lane-showcase-head">
            <div class="lane-tabs" role="tablist">
              <button
                v-for="item in copy.screens"
                :key="item.id"
                type="button"
                role="tab"
                :aria-selected="activeScreen.id === item.id"
                :class="['lane-tab', { active: activeScreen.id === item.id, 'is-video': item.isVideo }]"
                @click="activeScreenId = item.id"
              >
                <svg
                  v-if="item.isVideo"
                  class="lane-play-icon"
                  viewBox="0 0 12 12"
                  fill="currentColor"
                  aria-hidden="true"
                >
                  <path d="M3 2.2v7.6L9.8 6 3 2.2z" />
                </svg>
                {{ item.label }}
              </button>
            </div>
            <p class="lane-showcase-caption">{{ activeScreen.caption }}</p>
          </div>

          <div class="lane-window-bezel">
            <div class="lane-window">
              <div class="lane-window-chrome" aria-hidden="true">
                <div class="lane-dots">
                  <span />
                  <span />
                  <span />
                </div>
                <div class="lane-url-pill">{{ activeScreen.path }}</div>
                <div class="lane-chrome-spacer" />
              </div>
              <div class="lane-window-body">
                <video
                  v-if="activeScreen.isVideo"
                  :key="activeScreen.id"
                  :src="activeScreen.src"
                  :poster="activeScreen.poster"
                  autoplay
                  loop
                  muted
                  playsinline
                  controls
                  preload="metadata"
                  class="lane-screen-img"
                />
                <img
                  v-else
                  :key="activeScreen.id"
                  :src="activeScreen.src"
                  :alt="activeScreen.alt"
                  loading="eager"
                  decoding="async"
                  class="lane-screen-img"
                />
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>

    <!-- Reverse Agent Architecture -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.archTitle }}</h2>
          <p class="lane-sub">{{ copy.archDesc }}</p>
        </div>

        <div class="lane-diagram-card">
          <svg
            class="lane-diagram"
            viewBox="0 0 920 264"
            role="img"
            :aria-label="copy.archTitle"
          >
            <defs>
              <pattern id="lane-bp-grid" width="24" height="24" patternUnits="userSpaceOnUse">
                <path d="M 24 0 L 0 0 0 24" fill="none" class="svg-grid-stroke" stroke-width="1" />
              </pattern>
              <marker
                id="lane-arrow-teal"
                viewBox="0 0 10 10"
                refX="8"
                refY="5"
                markerWidth="6.5"
                markerHeight="6.5"
                orient="auto"
              >
                <path d="M 0 1.2 L 9 5 L 0 8.8 z" fill="currentColor" />
              </marker>
            </defs>

            <rect x="0" y="0" width="920" height="264" fill="url(#lane-bp-grid)" />

            <!-- Firewall vertical barrier -->
            <line x1="460" y1="22" x2="460" y2="242" class="svg-firewall" stroke-dasharray="4 5" />
            <rect x="398" y="14" width="124" height="24" rx="12" class="svg-fw-badge" />
            <text x="460" y="30" text-anchor="middle" class="svg-fw-text">{{ copy.svgFirewall }}</text>

            <!-- Server Node -->
            <g transform="translate(28, 64)">
              <rect x="0" y="0" width="268" height="136" rx="12" class="svg-node svg-node-primary" />
              <rect x="16" y="16" width="28" height="28" rx="7" fill="#18181B" />
              <path d="M24 23.5V33C24 34.4 25.1 35.5 26.5 35.5H35" stroke="#FAFAFA" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" fill="none" />
              <path d="M29 23.5V29C29 29.8 29.7 30.5 30.5 30.5H35" stroke="#14B8A6" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" fill="none" />
              <text x="54" y="31" class="svg-title">{{ copy.svgServer }}</text>
              <text x="54" y="48" class="svg-sub">{{ copy.svgServerSub }}</text>
              <line x1="16" y1="68" x2="252" y2="68" class="svg-divider" />
              <text x="16" y="92" class="svg-mono">POST /api/v1/agent/poll</text>
              <text x="16" y="114" class="svg-mono">HTTP / HTTPS :80 · :443</text>
            </g>

            <!-- Animated outbound flow curves -->
            <g class="svg-accent">
              <path
                d="M 612 78 C 504 78, 430 112, 306 118"
                fill="none"
                stroke="currentColor"
                stroke-width="2.2"
                stroke-dasharray="7 6"
                class="svg-flow-path"
                marker-end="url(#lane-arrow-teal)"
              />
              <path
                d="M 612 186 C 504 186, 430 152, 306 146"
                fill="none"
                stroke="currentColor"
                stroke-width="2.2"
                stroke-dasharray="7 6"
                class="svg-flow-path"
                marker-end="url(#lane-arrow-teal)"
              />
            </g>

            <!-- Center Callout -->
            <rect x="356" y="106" width="208" height="52" rx="10" class="svg-pill" />
            <text x="460" y="128" text-anchor="middle" class="svg-pill-title">{{ copy.svgOutbound }}</text>
            <text x="460" y="147" text-anchor="middle" class="svg-pill-sub">{{ copy.svgNoPorts }}</text>

            <!-- Remote Docker Host -->
            <g transform="translate(620, 32)">
              <rect x="0" y="0" width="272" height="92" rx="12" class="svg-node" />
              <circle cx="24" cy="30" r="4.5" class="svg-dot" />
              <text x="38" y="34" class="svg-title">{{ copy.svgDocker }}</text>
              <rect x="206" y="18" width="50" height="22" rx="11" class="svg-online-bg" />
              <text x="231" y="33" text-anchor="middle" class="svg-online-text">{{ copy.svgOnline }}</text>
              <text x="20" y="66" class="svg-sub">{{ copy.svgDockerSub }}</text>
            </g>

            <!-- Remote K8s Cluster -->
            <g transform="translate(620, 140)">
              <rect x="0" y="0" width="272" height="92" rx="12" class="svg-node" />
              <circle cx="24" cy="30" r="4.5" class="svg-dot" />
              <text x="38" y="34" class="svg-title">{{ copy.svgK8s }}</text>
              <rect x="206" y="18" width="50" height="22" rx="11" class="svg-online-bg" />
              <text x="231" y="33" text-anchor="middle" class="svg-online-text">{{ copy.svgOnline }}</text>
              <text x="20" y="66" class="svg-sub">{{ copy.svgK8sSub }}</text>
            </g>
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

    <!-- Bento Capabilities with Real Technical Micro-Previews -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.featuresTitle }}</h2>
          <p class="lane-sub">{{ copy.featuresDesc }}</p>
        </div>

        <div class="lane-bento">
          <!-- Card 1: Native YAML -->
          <article class="lane-bento-card">
            <div class="lane-bento-visual lane-mini-code">
              <div class="lane-mini-tabs">
                <span class="active">compose.yaml</span>
                <span>manifest.yaml</span>
                <span>.env</span>
              </div>
              <pre><code><span class="tk">services</span>:
  <span class="tk">api</span>:
    <span class="tk">image</span>: <span class="ts">ghcr.io/you/api:${TAG}</span>
    <span class="tk">restart</span>: <span class="ts">unless-stopped</span></code></pre>
            </div>
            <h3 class="lane-h3">{{ copy.feat1Title }}</h3>
            <p class="lane-body">{{ copy.feat1Body }}</p>
          </article>

          <!-- Card 2: 5-step pipeline + bash -->
          <article class="lane-bento-card">
            <div class="lane-bento-visual lane-mini-steps">
              <div v-for="(step, i) in copy.feat2Steps" :key="step" class="lane-step-row">
                <span class="lane-step-dot" aria-hidden="true">✓</span>
                <span class="lane-step-name">{{ step }}</span>
                <span class="lane-step-ms">{{ [120, 240, 1480, 690, 410][i] }}ms</span>
              </div>
            </div>
            <h3 class="lane-h3">{{ copy.feat2Title }}</h3>
            <p class="lane-body">{{ copy.feat2Body }}</p>
          </article>

          <!-- Card 3: Agent preflight -->
          <article class="lane-bento-card">
            <div class="lane-bento-visual lane-mini-code">
              <pre><code><span class="tp">$</span> lane -agent -check
<span class="tc">✓</span> token decoded · protocol v1
<span class="tc">✓</span> Docker 28.0 · Compose v5
<span class="tc">✓</span> server handshake OK (14ms)</code></pre>
            </div>
            <h3 class="lane-h3">{{ copy.feat3Title }}</h3>
            <p class="lane-body">{{ copy.feat3Body }}</p>
          </article>

          <!-- Card 4: Security badges -->
          <article class="lane-bento-card">
            <div class="lane-bento-visual lane-mini-badges">
              <span v-for="badge in copy.feat4Badges" :key="badge" class="lane-sec-badge">
                <span class="lane-sec-dot" aria-hidden="true" />
                {{ badge }}
              </span>
            </div>
            <h3 class="lane-h3">{{ copy.feat4Title }}</h3>
            <p class="lane-body">{{ copy.feat4Body }}</p>
          </article>
        </div>
      </div>
    </section>

    <!-- Honest Comparison -->
    <section class="lane-section lane-section-rule">
      <div class="lane-container">
        <div class="lane-section-head">
          <h2 class="lane-h2">{{ copy.compareTitle }}</h2>
          <p class="lane-sub">{{ copy.compareDesc }}</p>
        </div>

        <div class="lane-table-card">
          <table class="lane-table">
            <thead>
              <tr>
                <th
                  v-for="(col, idx) in copy.compareCols"
                  :key="col"
                  :class="{ 'is-lane-head': idx === 2 }"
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
                  :class="{ 'is-key': idx === 0, 'is-lane': idx === 2 }"
                >
                  {{ cell }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </section>

    <!-- Interactive Quick Start -->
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

        <div class="lane-code-window">
          <div class="lane-code-header">
            <span class="lane-code-file">{{ activeStart.filename }}</span>
            <button
              type="button"
              class="lane-copy-btn"
              :class="{ copied: copiedKey === activeStart.id }"
              @click="copyText(activeStart.id, activeStart.code)"
            >
              {{ copiedKey === activeStart.id ? copy.copiedLabel : copy.copyLabel }}
            </button>
          </div>
          <pre class="lane-code-pre"><code>{{ activeStart.code }}</code></pre>
        </div>

        <!-- Closing CTA Banner -->
        <div class="lane-cta-banner">
          <div class="lane-cta-copy">
            <img src="/favicon.svg" alt="" class="lane-cta-logo" aria-hidden="true" />
            <div>
              <h2 class="lane-cta-title">{{ copy.closingTitle }}</h2>
              <p class="lane-cta-desc">{{ copy.closingDesc }}</p>
            </div>
          </div>
          <div class="lane-actions lane-cta-actions">
            <a :href="copy.docsHref" class="lane-btn lane-btn-accent">
              {{ copy.closingDocs }}
            </a>
            <a :href="copy.securityHref" class="lane-btn lane-btn-banner-ghost">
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
  overflow-x: clip;
}

.lane-container {
  max-width: 1140px;
  margin: 0 auto;
  padding: 0 24px;
}

/* Hero */
.lane-hero {
  position: relative;
  padding: 64px 0 88px;
}

.lane-hero-bg {
  position: absolute;
  inset: 0;
  pointer-events: none;
  background-image:
    radial-gradient(ellipse 70% 48% at 50% 0%, var(--lane-accent-glow), transparent 72%),
    linear-gradient(to right, var(--lane-grid-line) 1px, transparent 1px),
    linear-gradient(to bottom, var(--lane-grid-line) 1px, transparent 1px);
  background-size: 100% 100%, 44px 44px, 44px 44px;
  mask-image: linear-gradient(to bottom, #000 0%, #000 55%, transparent 100%);
}

.lane-hero-inner {
  position: relative;
}

.lane-hero-copy {
  max-width: 780px;
  margin: 0 auto;
  text-align: center;
}

.lane-pill {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px 12px;
  border-radius: 999px;
  border: 1px solid var(--lane-border);
  background: var(--lane-surface-elevated);
  color: var(--lane-muted);
  font-size: 0.8rem;
  font-weight: 500;
  box-shadow: var(--lane-shadow-sm);
}

.lane-pulse {
  width: 7px;
  height: 7px;
  border-radius: 999px;
  background: var(--lane-accent);
  box-shadow: 0 0 0 3px var(--lane-accent-soft);
}

.lane-h1 {
  margin: 22px 0 0;
  font-size: clamp(2.15rem, 4.6vw, 3.5rem);
  line-height: 1.1;
  font-weight: 700;
  letter-spacing: -0.035em;
  color: var(--lane-ink);
}

.lane-lead {
  margin: 20px auto 0;
  font-size: 1.08rem;
  line-height: 1.72;
  color: var(--lane-muted);
  max-width: 60ch;
}

.lane-actions {
  margin-top: 28px;
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 12px;
}

.lane-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: 42px;
  padding: 0 20px;
  border-radius: 9px;
  font-size: 0.92rem;
  font-weight: 550;
  text-decoration: none;
  transition: transform 0.14s ease, opacity 0.14s ease, background-color 0.14s ease, border-color 0.14s ease;
}

.lane-btn:active {
  transform: translateY(1px);
}

.lane-icon {
  width: 17px;
  height: 17px;
}

.lane-btn-primary {
  background: var(--lane-btn-bg);
  color: var(--lane-btn-fg);
  box-shadow: var(--lane-shadow-sm);
}

.lane-btn-primary:hover {
  opacity: 0.88;
}

.lane-btn-secondary {
  border: 1px solid var(--lane-border-strong);
  background: var(--lane-surface-elevated);
  color: var(--lane-ink);
}

.lane-btn-secondary:hover {
  background: var(--lane-surface);
}

.lane-btn-accent {
  background: #14b8a6;
  color: #081211;
  font-weight: 600;
}

.lane-btn-accent:hover {
  background: #2dd4bf;
}

.lane-btn-banner-ghost {
  border: 1px solid rgba(255, 255, 255, 0.18);
  color: #edf1f8;
  background: rgba(255, 255, 255, 0.04);
}

.lane-btn-banner-ghost:hover {
  background: rgba(255, 255, 255, 0.10);
}

/* Command bar */
.lane-cmd-shell {
  margin: 26px auto 0;
  max-width: 720px;
  text-align: left;
}

.lane-cmd-line {
  display: flex;
  align-items: center;
  gap: 10px;
  background: var(--lane-code-bg);
  color: var(--lane-code-fg);
  border: 1px solid rgba(255, 255, 255, 0.10);
  border-radius: 10px;
  padding: 11px 12px 11px 15px;
  box-shadow: var(--lane-shadow-sm);
}

.lane-cmd-prompt {
  color: #2dd4bf;
  font-family: var(--vp-font-family-mono);
  font-size: 0.85rem;
  user-select: none;
  flex-shrink: 0;
}

.lane-cmd-text {
  font-family: var(--vp-font-family-mono);
  font-size: 0.81rem;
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
  padding: 0 11px;
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, 0.16);
  background: rgba(255, 255, 255, 0.06);
  color: var(--lane-code-fg);
  font-size: 0.76rem;
  font-weight: 500;
  cursor: pointer;
  transition: background-color 0.15s ease, border-color 0.15s ease, color 0.15s ease;
}

.lane-copy-btn:hover {
  background: rgba(255, 255, 255, 0.14);
}

.lane-copy-btn.copied {
  border-color: rgba(45, 212, 191, 0.55);
  color: #2dd4bf;
  background: rgba(20, 184, 166, 0.14);
}

.lane-facts {
  margin-top: 12px;
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 8px 20px;
}

.lane-fact {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 0.82rem;
  color: var(--lane-muted);
}

.lane-check {
  width: 14px;
  height: 14px;
  color: var(--lane-accent);
  flex-shrink: 0;
}

/* Showcase Browser Frame */
.lane-showcase {
  margin-top: 52px;
}

.lane-showcase-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 16px;
}

.lane-tabs {
  display: inline-flex;
  flex-wrap: wrap;
  gap: 4px;
  padding: 4px;
  border-radius: 10px;
  background: var(--lane-surface);
  border: 1px solid var(--lane-border);
}

.lane-tab {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 33px;
  padding: 0 14px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--lane-muted);
  font-size: 0.85rem;
  font-weight: 500;
  cursor: pointer;
  transition: color 0.15s ease, background-color 0.15s ease;
}

.lane-play-icon {
  width: 10px;
  height: 10px;
  color: var(--lane-accent);
}

.lane-tab:hover {
  color: var(--lane-ink);
}

.lane-tab.active {
  background: var(--lane-surface-elevated);
  color: var(--lane-ink);
  box-shadow: var(--lane-shadow-sm);
}

.lane-showcase-caption {
  margin: 0;
  font-size: 0.88rem;
  color: var(--lane-muted);
}

.lane-window-bezel {
  padding: 7px;
  border-radius: 18px;
  background: linear-gradient(180deg, var(--lane-surface), transparent);
  border: 1px solid var(--lane-border);
  box-shadow: var(--lane-shadow-lg);
}

.lane-window {
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid var(--lane-border);
  background: var(--lane-surface-elevated);
}

.lane-window-chrome {
  display: grid;
  grid-template-columns: 72px 1fr 72px;
  align-items: center;
  height: 38px;
  padding: 0 14px;
  background: var(--lane-surface);
  border-bottom: 1px solid var(--lane-border);
}

.lane-dots {
  display: flex;
  gap: 6px;
}

.lane-dots span {
  width: 10px;
  height: 10px;
  border-radius: 999px;
  background: var(--lane-border-strong);
}

.lane-url-pill {
  justify-self: center;
  padding: 2px 14px;
  border-radius: 6px;
  background: var(--lane-surface-elevated);
  border: 1px solid var(--lane-border);
  font-family: var(--vp-font-family-mono);
  font-size: 0.74rem;
  color: var(--lane-subtle);
}

.lane-window-body {
  background: var(--lane-surface);
}

.lane-screen-img {
  display: block;
  width: 100%;
  height: auto;
  animation: laneFade 0.2s ease;
}

@keyframes laneFade {
  from {
    opacity: 0.65;
  }
  to {
    opacity: 1;
  }
}

/* Sections */
.lane-section {
  padding: 84px 0;
}

.lane-section-rule {
  border-top: 1px solid var(--lane-border);
}

.lane-section-head {
  max-width: 680px;
  margin-bottom: 36px;
}

.lane-h2 {
  margin: 0;
  font-size: clamp(1.6rem, 3vw, 2.2rem);
  line-height: 1.18;
  font-weight: 660;
  letter-spacing: -0.03em;
  color: var(--lane-ink);
}

.lane-sub {
  margin: 12px 0 0;
  font-size: 0.99rem;
  line-height: 1.72;
  color: var(--lane-muted);
}

.lane-h3 {
  margin: 0;
  font-size: 1.05rem;
  font-weight: 620;
  letter-spacing: -0.015em;
  color: var(--lane-ink);
}

.lane-body {
  margin: 8px 0 0;
  font-size: 0.92rem;
  line-height: 1.68;
  color: var(--lane-muted);
}

/* Diagram */
.lane-diagram-card {
  border: 1px solid var(--lane-border);
  border-radius: 14px;
  background: var(--lane-surface);
  overflow-x: auto;
  box-shadow: var(--lane-shadow-sm);
}

.lane-diagram {
  display: block;
  width: 100%;
  min-width: 720px;
  height: auto;
}

.svg-grid-stroke {
  stroke: var(--lane-grid-line);
}

.svg-firewall {
  stroke: var(--lane-border-strong);
  stroke-width: 1.4;
}

.svg-fw-badge {
  fill: var(--lane-surface-elevated);
  stroke: var(--lane-border-strong);
  stroke-width: 1;
}

.svg-fw-text {
  fill: var(--lane-subtle);
  font-size: 11px;
  font-weight: 500;
  font-family: var(--vp-font-family-base);
}

.svg-node {
  fill: var(--lane-surface-elevated);
  stroke: var(--lane-border-strong);
  stroke-width: 1.2;
}

.svg-node-primary {
  stroke: var(--lane-accent);
  stroke-width: 1.6;
}

.svg-divider {
  stroke: var(--lane-border);
  stroke-width: 1;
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

.svg-flow-path {
  animation: laneFlow 1.6s linear infinite;
}

@keyframes laneFlow {
  from {
    stroke-dashoffset: 26;
  }
  to {
    stroke-dashoffset: 0;
  }
}

@media (prefers-reduced-motion: reduce) {
  .svg-flow-path,
  .lane-screen-img {
    animation: none;
  }
}

.svg-pill {
  fill: var(--lane-surface-elevated);
  stroke: var(--lane-border-strong);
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
  font-weight: 600;
  font-family: var(--vp-font-family-base);
}

.svg-online-bg {
  fill: var(--lane-accent-soft);
}

.svg-online-text {
  fill: var(--lane-accent);
  font-size: 11px;
  font-weight: 600;
  font-family: var(--vp-font-family-mono);
}

.lane-two-col {
  margin-top: 32px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 28px 48px;
}

/* Bento Capabilities */
.lane-bento {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px;
}

.lane-bento-card {
  display: flex;
  flex-direction: column;
  padding: 24px;
  border-radius: 14px;
  border: 1px solid var(--lane-border);
  background: var(--lane-surface-elevated);
  box-shadow: var(--lane-shadow-sm);
}

.lane-bento-visual {
  margin-bottom: 20px;
  border-radius: 10px;
  border: 1px solid var(--lane-border);
  min-height: 132px;
  display: flex;
  flex-direction: column;
  justify-content: center;
}

.lane-mini-code {
  background: var(--lane-code-bg);
  border-color: rgba(255, 255, 255, 0.08);
  padding: 12px 14px;
  overflow-x: auto;
}

.lane-mini-tabs {
  display: flex;
  gap: 8px;
  margin-bottom: 10px;
  padding-bottom: 8px;
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
  font-family: var(--vp-font-family-mono);
  font-size: 0.72rem;
  color: var(--lane-code-muted);
}

.lane-mini-tabs span.active {
  color: #2dd4bf;
  font-weight: 600;
}

.lane-mini-code pre {
  margin: 0;
  font-family: var(--vp-font-family-mono);
  font-size: 0.78rem;
  line-height: 1.65;
  color: var(--lane-code-fg);
}

.tk {
  color: #5eead4;
}

.ts {
  color: #93c5fd;
}

.tp {
  color: #2dd4bf;
}

.tc {
  color: #34d399;
}

.lane-mini-steps {
  background: var(--lane-surface);
  padding: 10px 14px;
  gap: 6px;
}

.lane-step-row {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 0.8rem;
  font-family: var(--vp-font-family-mono);
}

.lane-step-dot {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 17px;
  height: 17px;
  border-radius: 999px;
  background: var(--lane-accent-soft);
  color: var(--lane-accent);
  font-size: 0.68rem;
  font-weight: 700;
}

.lane-step-name {
  color: var(--lane-ink);
  flex: 1;
}

.lane-step-ms {
  color: var(--lane-subtle);
  font-size: 0.74rem;
}

.lane-mini-badges {
  background: var(--lane-surface);
  padding: 16px;
  flex-direction: row;
  flex-wrap: wrap;
  align-content: center;
  gap: 8px;
}

.lane-sec-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 11px;
  border-radius: 8px;
  background: var(--lane-surface-elevated);
  border: 1px solid var(--lane-border);
  font-size: 0.78rem;
  font-weight: 500;
  color: var(--lane-ink);
}

.lane-sec-dot {
  width: 6px;
  height: 6px;
  border-radius: 999px;
  background: var(--lane-accent);
}

/* Comparison Table */
.lane-table-card {
  border: 1px solid var(--lane-border);
  border-radius: 14px;
  overflow-x: auto;
  background: var(--lane-surface-elevated);
  box-shadow: var(--lane-shadow-sm);
}

.lane-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.92rem;
}

.lane-table th,
.lane-table td {
  padding: 15px 18px;
  text-align: left;
  border-bottom: 1px solid var(--lane-border);
}

.lane-table tbody tr:last-child td {
  border-bottom: 0;
}

.lane-table th {
  font-weight: 600;
  color: var(--lane-ink);
  font-size: 0.85rem;
  background: var(--lane-surface);
}

.lane-table th.is-lane-head {
  background: var(--lane-accent-soft);
  color: var(--lane-accent-strong);
}

.dark .lane-table th.is-lane-head {
  color: var(--lane-accent);
}

.lane-table td {
  color: var(--lane-muted);
}

.lane-table td.is-key {
  color: var(--lane-ink);
  font-weight: 550;
}

.lane-table td.is-lane {
  background: var(--lane-accent-soft);
  color: var(--lane-ink);
  font-weight: 550;
}

/* Quick Start Code Window */
.lane-start-tabs {
  margin-bottom: 14px;
}

.lane-start-summary {
  margin: 0 0 14px;
  font-size: 0.92rem;
  color: var(--lane-muted);
}

.lane-code-window {
  border-radius: 12px;
  overflow: hidden;
  border: 1px solid rgba(255, 255, 255, 0.10);
  background: var(--lane-code-bg);
  box-shadow: var(--lane-shadow-sm);
}

.lane-code-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px 10px 18px;
  background: var(--lane-code-bar);
  border-bottom: 1px solid rgba(255, 255, 255, 0.08);
}

.lane-code-file {
  font-family: var(--vp-font-family-mono);
  font-size: 0.78rem;
  color: var(--lane-code-muted);
}

.lane-code-pre {
  margin: 0;
  padding: 18px 20px;
  overflow-x: auto;
  font-family: var(--vp-font-family-mono);
  font-size: 0.84rem;
  line-height: 1.68;
  color: var(--lane-code-fg);
}

/* Closing Banner */
.lane-cta-banner {
  margin-top: 56px;
  padding: 36px 36px;
  border-radius: 16px;
  background:
    radial-gradient(ellipse 65% 120% at 100% 0%, rgba(20, 184, 166, 0.22), transparent 60%),
    #10141d;
  border: 1px solid rgba(255, 255, 255, 0.10);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 24px;
  box-shadow: var(--lane-shadow-lg);
}

.lane-cta-copy {
  display: flex;
  align-items: center;
  gap: 18px;
}

.lane-cta-logo {
  width: 44px;
  height: 44px;
  flex-shrink: 0;
}

.lane-cta-title {
  margin: 0;
  font-size: 1.35rem;
  font-weight: 650;
  letter-spacing: -0.02em;
  color: #f4f6fa;
}

.lane-cta-desc {
  margin: 6px 0 0;
  font-size: 0.92rem;
  color: #9ba5b8;
}

.lane-cta-actions {
  margin-top: 0;
}

@media (max-width: 768px) {
  .lane-hero {
    padding: 40px 0 60px;
  }

  .lane-section {
    padding: 56px 0;
  }

  .lane-two-col,
  .lane-bento {
    grid-template-columns: 1fr;
  }

  .lane-window-chrome {
    grid-template-columns: 54px 1fr 12px;
  }

  .lane-cta-banner {
    padding: 26px 22px;
  }
}
</style>
