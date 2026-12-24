import { defineConfig } from 'vitepress'
import { withMermaid } from 'vitepress-plugin-mermaid'

export default withMermaid(
  defineConfig({
    title: 'PanoptiCore',
    description:
      'Enterprise Architecture Management (EAM) & Schwarz ARM Platform — User, Admin, Operator & Integration Documentation',
    lang: 'en-US',
    base: '/PanoptiCore/',
    cleanUrls: true,
    lastUpdated: true,
    ignoreDeadLinks: false,

    head: [
      ['link', { rel: 'icon', type: 'image/svg+xml', href: '/PanoptiCore/favicon.svg' }],
      ['meta', { name: 'theme-color', content: '#0B2545' }],
    ],

    themeConfig: {
      logo: '/favicon.svg',
      siteTitle: 'PanoptiCore Docs',

      search: {
        provider: 'local',
      },

      nav: [
        { text: 'User Guide', link: '/user-guide/', activeMatch: '/user-guide/' },
        { text: 'Admin Guide', link: '/admin-guide/', activeMatch: '/admin-guide/' },
        { text: 'Operator Guide', link: '/operator-guide/', activeMatch: '/operator-guide/' },
        { text: 'API & MCP', link: '/integrations/rest-api', activeMatch: '/integrations/' },
      ],

      sidebar: {
        '/user-guide/': [
          {
            text: 'User Guide',
            items: [
              { text: 'Overview & Navigation', link: '/user-guide/' },
              { text: 'Inventory & Advanced Filters', link: '/user-guide/inventory-and-filters' },
              { text: 'Capability Maps & Heatmaps', link: '/user-guide/capability-maps' },
              { text: 'ARM Diagrams & Impact', link: '/user-guide/arm-diagrams' },
              { text: 'ADRs & Component SBOM', link: '/user-guide/adrs-and-sbom' },
              { text: 'Quality Seal & Ownership', link: '/user-guide/quality-seal-and-ownership' },
              { text: 'Teams & Organization Chart', link: '/user-guide/organization' },
              { text: 'Roadmap & Scenarios', link: '/user-guide/roadmap-and-scenarios' },
              { text: 'Technology Risk', link: '/user-guide/technology-risk' },
              { text: 'Tasks & Surveys', link: '/user-guide/tasks-and-surveys' },
            ],
          },
        ],
        '/admin-guide/': [
          {
            text: 'Administration',
            items: [
              { text: 'Admin Configuration Guide', link: '/admin-guide/' },
            ],
          },
        ],
        '/operator-guide/': [
          {
            text: 'Operator Guide',
            items: [
              { text: 'Architecture & Configuration', link: '/operator-guide/' },
              { text: 'Docker Compose', link: '/operator-guide/docker-compose' },
              { text: 'Kubernetes', link: '/operator-guide/kubernetes' },
              { text: 'Cloud Foundry', link: '/operator-guide/cloud-foundry' },
            ],
          },
        ],
        '/integrations/': [
          {
            text: 'Integrations & Automation',
            items: [
              { text: 'Public REST API (OpenAPI 3.1)', link: '/integrations/rest-api' },
              { text: 'Native MCP Server (/mcp)', link: '/integrations/mcp' },
            ],
          },
        ],
        '/contributing/': [
          {
            text: 'Contributing to Docs',
            items: [
              { text: 'UI Screenshot Guidelines', link: '/contributing/screenshots' },
            ],
          },
        ],
      },

      socialLinks: [
        { icon: 'github', link: 'https://github.com/thaberkern/panopticore' },
      ],

      footer: {
        message: 'PanoptiCore — Enterprise Architecture Management & Schwarz ARM',
        copyright: 'Harbor Mint Documentation Portal',
      },
    },

    mermaid: {
      theme: 'base',
      themeVariables: {
        primaryColor: '#DDFBF0',
        primaryTextColor: '#0F1B2D',
        primaryBorderColor: '#2CCB98',
        lineColor: '#5F6B7E',
        secondaryColor: '#F5F7FA',
        tertiaryColor: '#FFFFFF',
      },
    },
  }),
)
