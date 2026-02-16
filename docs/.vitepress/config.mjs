const repo = process.env.GITHUB_REPOSITORY || '';
const repoName = repo.split('/')[1] || '';
const base = process.env.GITHUB_ACTIONS === 'true' && repoName ? `/${repoName}/` : '/';

/** @type {import('vitepress').UserConfig} */
export default {
  title: 'TestForge',
  description: 'Deterministic schema-driven API payload generation tool',
  base,
  ignoreDeadLinks: true,
  themeConfig: {
    nav: [
      { text: 'Guide', link: '/guide/getting-started' },
      { text: 'API', link: '/api/cli-usage' },
      { text: 'GitHub', link: 'https://github.com/anoopsimon/testforge' }
    ],
    sidebar: {
      '/guide/': [
        {
          text: 'Guide',
          items: [
            { text: 'Introduction', link: '/guide/introduction' },
            { text: 'Getting Started', link: '/guide/getting-started' },
            { text: 'First-Time Setup', link: '/guide/first-time-setup' },
            { text: 'Use Cases', link: '/guide/use-cases' },
            { text: 'Supported vs Not Supported', link: '/guide/supported' }
          ]
        }
      ],
      '/api/': [
        {
          text: 'API & Integration',
          items: [
            { text: 'CLI Usage (cURL)', link: '/api/cli-usage' },
            { text: 'Node.js Example', link: '/api/node-example' },
            { text: 'Java Example', link: '/api/java-example' }
          ]
        }
      ]
    },
    socialLinks: [{ icon: 'github', link: 'https://github.com/anoopsimon/testforge' }],
    outline: {
      level: [2, 3],
      label: 'On this page'
    }
  }
};
