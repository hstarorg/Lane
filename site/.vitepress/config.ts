import { defineConfig } from 'vitepress'

const SITE_URL = 'https://lane.hstar.org'
const GITHUB_URL = 'https://github.com/hstarorg/Lane'

export default defineConfig({
  title: 'Lane',
  cleanUrls: true,
  lastUpdated: true,
  sitemap: {
    hostname: SITE_URL,
  },

  head: [
    ['link', { rel: 'icon', type: 'image/svg+xml', href: '/favicon.svg' }],
    ['meta', { name: 'theme-color', content: '#14b8a6' }],
    ['meta', { property: 'og:type', content: 'website' }],
    ['meta', { property: 'og:site_name', content: 'Lane' }],
    ['meta', { property: 'og:url', content: SITE_URL }],
    ['meta', { property: 'og:image', content: `${SITE_URL}/images/og.png` }],
    ['meta', { property: 'og:image:width', content: '1200' }],
    ['meta', { property: 'og:image:height', content: '630' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
    ['meta', { name: 'twitter:image', content: `${SITE_URL}/images/og.png` }],
  ],

  themeConfig: {
    logo: '/favicon.svg',
    siteTitle: 'Lane',
    search: {
      provider: 'local',
      options: {
        locales: {
          root: {
            translations: {
              button: { buttonText: '搜索文档', buttonAriaLabel: '搜索文档' },
              modal: {
                noResultsText: '没有找到相关内容',
                resetButtonTitle: '清除查询条件',
                footer: { selectText: '选择', navigateText: '切换', closeText: '关闭' },
              },
            },
          },
        },
      },
    },
    socialLinks: [
      { icon: 'github', link: GITHUB_URL },
    ],
  },

  locales: {
    root: {
      label: '简体中文',
      lang: 'zh-CN',
      description: '面向个人开发者的轻量级自托管部署平台，一个单二进制统一管理 Docker Compose 与 Kubernetes。',
      themeConfig: {
        nav: [
          { text: '快速开始', link: '/guide/quick-start' },
          { text: '远程 Agent', link: '/guide/remote-agent' },
          { text: '安全与反代', link: '/guide/security' },
          { text: '配置参考', link: '/guide/configuration' },
        ],
        sidebar: {
          '/guide/': [
            {
              text: '使用指南',
              items: [
                { text: '快速开始', link: '/guide/quick-start' },
                { text: '接入远程 Agent', link: '/guide/remote-agent' },
                { text: '私有镜像仓库', link: '/guide/registries' },
                { text: '安全与反向代理', link: '/guide/security' },
                { text: '环境变量与配置', link: '/guide/configuration' },
              ],
            },
          ],
        },
        outline: { label: '本页目录', level: [2, 3] },
        docFooter: { prev: '上一篇', next: '下一篇' },
        lastUpdated: { text: '最后更新于' },
        returnToTopLabel: '回到顶部',
        sidebarMenuLabel: '菜单',
        darkModeSwitchLabel: '外观',
        lightModeSwitchTitle: '切换到浅色模式',
        darkModeSwitchTitle: '切换到深色模式',
        editLink: {
          pattern: `${GITHUB_URL}/edit/main/site/:path`,
          text: '在 GitHub 上编辑此页',
        },
        footer: {
          message:
            '基于 <a href="https://github.com/hstarorg/Lane/blob/main/LICENSE" target="_blank" rel="noreferrer">MITNC-1.1</a>（Source-Available / Anti-Capture）发布 · <a href="https://github.com/hstarorg/Lane/releases" target="_blank" rel="noreferrer">Releases</a> · <a href="https://github.com/hstarorg/Lane/blob/main/CHANGELOG.md" target="_blank" rel="noreferrer">Changelog</a> · <a href="https://github.com/hstarorg/Lane/issues" target="_blank" rel="noreferrer">Issues</a>',
          copyright: 'Copyright © 2026 hstarorg',
        },
      },
    },

    en: {
      label: 'English',
      lang: 'en-US',
      link: '/en/',
      description: 'Lightweight self-hosted deployment platform for Docker Compose and Kubernetes. One binary, zero inbound ports.',
      themeConfig: {
        nav: [
          { text: 'Quick Start', link: '/en/guide/quick-start' },
          { text: 'Remote Agent', link: '/en/guide/remote-agent' },
          { text: 'Security & Proxy', link: '/en/guide/security' },
          { text: 'Configuration', link: '/en/guide/configuration' },
        ],
        sidebar: {
          '/en/guide/': [
            {
              text: 'Guide',
              items: [
                { text: 'Quick Start', link: '/en/guide/quick-start' },
                { text: 'Remote Agent', link: '/en/guide/remote-agent' },
                { text: 'Private Registries', link: '/en/guide/registries' },
                { text: 'Security & Reverse Proxy', link: '/en/guide/security' },
                { text: 'Configuration', link: '/en/guide/configuration' },
              ],
            },
          ],
        },
        outline: { label: 'On this page', level: [2, 3] },
        editLink: {
          pattern: `${GITHUB_URL}/edit/main/site/:path`,
          text: 'Edit this page on GitHub',
        },
        footer: {
          message:
            'Released under <a href="https://github.com/hstarorg/Lane/blob/main/LICENSE" target="_blank" rel="noreferrer">MITNC-1.1</a> (Source-Available / Anti-Capture) · <a href="https://github.com/hstarorg/Lane/releases" target="_blank" rel="noreferrer">Releases</a> · <a href="https://github.com/hstarorg/Lane/blob/main/CHANGELOG.md" target="_blank" rel="noreferrer">Changelog</a> · <a href="https://github.com/hstarorg/Lane/issues" target="_blank" rel="noreferrer">Issues</a>',
          copyright: 'Copyright © 2026 hstarorg',
        },
      },
    },
  },
})
