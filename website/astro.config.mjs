import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';

export default defineConfig({
  site: 'https://dev-gale.github.io',
  base: '/keel',
  integrations: [
    starlight({
      title: 'Keel',
      description: 'Keel（龙骨）：对人和 AI 都友好的中后台框架',
      defaultLocale: 'root',
      locales: {
        root: { label: '简体中文', lang: 'zh-CN' },
      },
      logo: {
        src: './src/assets/logo.svg',
        alt: 'Keel',
      },
      social: [
        { icon: 'github', label: 'GitHub', href: 'https://github.com/dev-gale/keel' },
      ],
      customCss: ['./src/styles/starlight.css'],
      sidebar: [
        {
          label: '框架指南',
          items: [{ autogenerate: { directory: 'guide' } }],
        },
        {
          label: '参考文档',
          items: [
            'docs/configuration',
            'docs/scripts',
            'docs/migrations',
            'docs/api',
            'docs/llms-txt',
            'docs/skills',
            'docs/mcp',
            'docs/security',
            'docs/faq',
            'docs/release-workflow',
            'docs/changelog',
          ],
        },
      ],
      head: [
        {
          tag: 'link',
          attrs: { rel: 'icon', type: 'image/svg+xml', href: '/keel/favicon.svg' },
        },
        {
          tag: 'meta',
          attrs: { property: 'og:image', content: 'https://dev-gale.github.io/keel/og-default.png' },
        },
        {
          tag: 'meta',
          attrs: { property: 'og:type', content: 'website' },
        },
        {
          tag: 'meta',
          attrs: { name: 'twitter:card', content: 'summary_large_image' },
        },
      ],
      lastUpdated: true,
      pagination: true,
      tableOfContents: { minHeadingLevel: 2, maxHeadingLevel: 3 },
    }),
  ],
});
