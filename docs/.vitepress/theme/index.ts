import type { Theme } from 'vitepress'
import DefaultTheme from 'vitepress/theme'
import FlowDiagram from './FlowDiagram.vue'

export default {
  extends: DefaultTheme,
  enhanceApp({ app }) {
    app.component('FlowDiagram', FlowDiagram)
  },
} satisfies Theme
