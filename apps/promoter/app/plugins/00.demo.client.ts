/**
 * Browser-only demo (docs/DEMO.md). nuxt.config.ts registers this plugin only
 * when the app is built with NUXT_DEMO=1, so normal builds contain neither
 * app/demo nor the dev mocks.
 */
export default defineNuxtPlugin({
  name: 'klubhub-demo',
  enforce: 'pre',
  async setup() {
    const { startDemo } = await import('../demo')
    return { provide: { demo: startDemo(useRuntimeConfig().app.baseURL) } }
  },
})
