import { defineConfig } from 'vitepress'

const siteURL = 'https://vrc-tsuyaku.toki317.dev'
const repository = 'https://github.com/motoki317/vrc-tsuyaku'

export default defineConfig({
  title: 'VRC Tsuyaku',
  description: 'Speech translation for VRChat that runs on your PC’s CPU.',
  // plans/ holds gitignored working notes.
  srcExclude: ['plans/**'],
  // The Japanese install guide doubles as release notes, so it cannot carry frontmatter. lang="ja" picks Japanese glyphs for kanji.
  transformHtml: (html, id) => (id.endsWith('/install.ja.html') ? html.replace('<html lang="en-US"', '<html lang="ja"') : html),
  head: [
    ['link', { rel: 'icon', href: '/logo.svg' }],
    // Link previews such as Slack's need an absolute image URL.
    ['meta', { property: 'og:image', content: `${siteURL}/translation.png` }],
    ['meta', { property: 'og:image:width', content: '1200' }],
    ['meta', { property: 'og:image:height', content: '750' }],
    ['meta', { name: 'twitter:card', content: 'summary_large_image' }],
  ],
  transformHead: ({ title, description }) => [
    ['meta', { property: 'og:title', content: title }],
    ['meta', { property: 'og:description', content: description }],
  ],
  themeConfig: {
    logo: '/logo.svg',
    // Japanese exists only for the install guide, so it is a link here instead of a locale with one page.
    nav: [{ text: '日本語', link: '/install.ja' }],
    // Each parent page holds what its children share, and each child holds one variant.
    // Settings children follow the order of the app's Settings screen.
    sidebar: [
      { text: 'Design', link: '/design' },
      { text: 'Install', link: '/install' },
      {
        text: 'Settings',
        link: '/settings/',
        items: [
          { text: 'Languages and models', link: '/settings/languages' },
          { text: 'Audio', link: '/settings/audio' },
          { text: 'Glossary', link: '/settings/glossary' },
          { text: 'Chatbox', link: '/settings/chatbox' },
        ],
      },
      {
        text: 'Development',
        link: '/development/',
        items: [{ text: 'Haas export', link: '/development/haas-export' }],
      },
    ],
    outline: [2, 3],
    search: { provider: 'local' },
    socialLinks: [{ icon: 'github', link: repository }],
    editLink: {
      pattern: `${repository}/edit/main/docs/:path`,
    },
  },
})
