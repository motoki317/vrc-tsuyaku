import { defineConfig } from 'vitepress'

const siteURL = 'https://vrc-tsuyaku.toki317.dev'
const repository = 'https://github.com/motoki317/vrc-tsuyaku'
const editLink = `${repository}/edit/main/docs/:path`

export default defineConfig({
  title: 'VRC Tsuyaku',
  // plans/ holds gitignored working notes.
  srcExclude: ['plans/**'],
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
    outline: [2, 3],
    search: {
      provider: 'local',
      options: {
        locales: {
          ja: {
            translations: {
              button: { buttonText: '検索', buttonAriaLabel: '検索' },
              modal: {
                displayDetails: '詳細を表示',
                resetButtonTitle: '検索をリセット',
                backButtonTitle: '検索を閉じる',
                noResultsText: '見つかりません',
                footer: { selectText: '選択', navigateText: '移動', closeText: '閉じる' },
              },
            },
          },
        },
      },
    },
    socialLinks: [{ icon: 'github', link: repository }],
  },
  // Each locale keeps the same sidebar shape, so the language menu always lands on the matching page.
  locales: {
    root: {
      label: 'English',
      lang: 'en-US',
      description: 'Speech translation for VRChat that runs on your PC’s CPU.',
      themeConfig: {
        // Each parent page holds what its children share, and each child holds one variant.
        // Settings children follow the order of the app's Settings screen.
        sidebar: [
          { text: 'How it works', link: '/design' },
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
          { text: 'Development', link: '/development/' },
        ],
        editLink: { pattern: editLink },
      },
    },
    ja: {
      label: '日本語',
      // lang="ja" picks Japanese glyphs for kanji.
      lang: 'ja',
      description: 'PCのCPUで動く、VRChat向けの音声翻訳アプリ',
      themeConfig: {
        // Labels follow the app's Japanese UI.
        sidebar: [
          { text: 'しくみ', link: '/ja/design' },
          { text: 'インストール', link: '/ja/install' },
          {
            text: '設定',
            link: '/ja/settings/',
            items: [
              { text: '言語とモデル', link: '/ja/settings/languages' },
              { text: '音声', link: '/ja/settings/audio' },
              { text: '単語登録', link: '/ja/settings/glossary' },
              { text: 'チャットボックス', link: '/ja/settings/chatbox' },
            ],
          },
          { text: '開発', link: '/ja/development/' },
        ],
        editLink: { pattern: editLink, text: 'GitHubでこのページを編集' },
        outline: { level: [2, 3], label: '目次' },
        docFooter: { prev: '前のページ', next: '次のページ' },
        langMenuLabel: '言語を変更',
        returnToTopLabel: 'ページの先頭へ',
        sidebarMenuLabel: 'メニュー',
        darkModeSwitchLabel: '外観',
        lightModeSwitchTitle: 'ライトモードに切り替え',
        darkModeSwitchTitle: 'ダークモードに切り替え',
        notFound: {
          title: 'ページが見つかりません',
          quote: 'URLが正しいか確認してください。',
          linkLabel: 'ホームへ移動',
          linkText: 'ホームへ',
        },
      },
    },
  },
})
