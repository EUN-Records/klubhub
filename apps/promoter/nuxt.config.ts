import { fileURLToPath } from 'node:url'
import { defineNuxtConfig } from 'nuxt/config'
import demoMocks from './demo-vite-plugin.mjs'

// KlubHub Promoter — admin UI for promoters, collectives and organisers.
//
// Same frontend contract as KlubHub DJ:
//   - Dev without NUXT_PUBLIC_API_BASE: /api/v1/* is served by the mock
//     handlers under server/api/v1/ (frontend-only loop).
//   - Production: /api/v1/* is proxied to the Go promoter API; a build
//     without NUXT_PUBLIC_API_BASE is refused.
//
// Self-hosted Promoter is a private, admin-only tool (plan D2): public
// event pages, RSVP and submission links are a SaaS surface.
// Browser-only demo build (docs/DEMO.md): `NUXT_DEMO=1 nuxi generate`. A
// static SPA that runs the mock handlers in the browser: no Go API, no Nitro
// server. NUXT_APP_BASE_URL overrides the /demo/promoter/ base locally.
const isDemo = process.env.NUXT_DEMO === '1' || process.env.NUXT_DEMO === 'true'
const demoBaseURL = process.env.NUXT_APP_BASE_URL || '/demo/promoter/'
// Prerendered as SPA shells so direct links work on static hosting. Other
// paths (one event, one venue) come back through the site's 404.html.
const DEMO_ROUTES = [
  '/', '/events', '/events/new', '/venues', '/venues/new', '/guests', '/ban-list', '/door', '/audience', '/campaigns', '/bookings',
  '/settings', '/account/security', '/now', '/login',
]

if (process.env.NODE_ENV === 'production' && !process.env.NUXT_PUBLIC_API_BASE && !isDemo) {
  throw new Error(
    'Refusing to build a production Nuxt image without NUXT_PUBLIC_API_BASE. ' +
      'Set it to the Go promoter API base (e.g. http://127.0.0.1:8081).',
  )
}

const isProd = process.env.NODE_ENV === 'production'

export default defineNuxtConfig({
  // Kinetic HUD design system (absolute file path; see apps/dj/nuxt.config.ts).
  extends: [fileURLToPath(new URL('../../libs/ui/nuxt.config.ts', import.meta.url))],
  workspaceDir: '../../',
  // The static demo has no server to send headers from or to connect to NATS.
  modules: isDemo ? ['@pinia/nuxt'] : ['@pinia/nuxt', 'nuxt-security', 'nuxt-nats'],
  hooks: {
    // Decided at build time, so no runtime setting can bring the demo code
    // or the mocks into a normal build.
    'app:resolve'(app) {
      if (!isDemo) app.plugins = app.plugins.filter(plugin => !plugin.src.endsWith('/plugins/00.demo.client.ts'))
    },
    // The door app needs a camera, a service worker and a second phone.
    'pages:extend'(pages) {
      const door = pages.find(page => page.path === '/door')
      if (isDemo && door) door.file = fileURLToPath(new URL('./app/demo/DoorPage.vue', import.meta.url))
    },
  },
  devtools: { enabled: true },
  devServer: {
    host: 'localhost',
    // 4200 is KlubHub DJ, 4300 the static site preview.
    port: 4400,
  },
  typescript: {
    typeCheck: false,
    tsConfig: {
      extends: '../../../tsconfig.base.json',
      // The base is tuned for Nx composite libraries (declaration emit). An
      // app is only type-checked, never emitted, and declaration emit makes
      // inferred types from pnpm-nested packages unnameable (TS2742).
      compilerOptions: {
        composite: false,
        declarationMap: false,
        emitDeclarationOnly: false,
        noEmit: true,
      },
    },
  },
  css: ['~/assets/css/styles.css'],
  // jsQR is imported lazily by the door scanner; pre-bundle it so the dev
  // server does not re-optimise (and reload the page) on first use.
  vite: { optimizeDeps: { include: ['jsqr'] }, plugins: isDemo ? [demoMocks()] : [] },

  // Security headers and rate limits (pattern from OpenSchild's config).
  // CSP keeps nuxt-security's defaults: per-request nonce on inline scripts
  // (the theme bootstrap), 'unsafe-inline' only on style-src for Vite/Tailwind.
  security: {
    headers: {
      xFrameOptions: isProd ? 'DENY' : 'SAMEORIGIN',
      xContentTypeOptions: 'nosniff',
      referrerPolicy: 'strict-origin-when-cross-origin',
      xXSSProtection: '0',
      // The door registers a service worker (public/door-sw.js); script-src
      // uses 'strict-dynamic', which would otherwise block it.
      contentSecurityPolicy: { 'worker-src': ["'self'"] },
    },
    rateLimiter: isProd ? { tokensPerInterval: 150, interval: 300000, headers: true } : false,
  },

  // nuxt-nats (the Nuxt server only consumes; the Go API owns publishing
  // through its outbox). Servers and credentials come from NUXT_NATS_*
  // env vars at runtime. The module's health endpoint reports JetStream
  // account stats, so it stays off; health is aggregated by the Go API.
  nats: {
    servers: ['nats://localhost:4222'],
    health: { enabled: false },
  },

  routeRules: {
    // The door scanner needs the camera; every other page keeps camera=().
    '/door': {
      security: { headers: { permissionsPolicy: { camera: ['self'] } } },
    },
    // Auth routes (added with platform/auth): tighter limit per client.
    '/api/v1/auth/**': {
      security: { rateLimiter: isProd ? { tokensPerInterval: 10, interval: 60000 } : false },
    },
    // One-time door codes are 50 random bits; the limit only stops floods.
    '/api/v1/door/pair': {
      security: { rateLimiter: isProd ? { tokensPerInterval: 10, interval: 60000 } : false },
    },
    ...(process.env.NUXT_PUBLIC_API_BASE && !isDemo
      ? { '/api/v1/**': { proxy: process.env.NUXT_PUBLIC_API_BASE + '/api/v1/**' } }
      : {}),
  },
  nitro: isDemo
    ? { prerender: { crawlLinks: false, routes: DEMO_ROUTES }, output: { dir: '.output-demo' } }
    : process.env.NUXT_PUBLIC_API_BASE
    ? {
        devProxy: {
          '/api/v1': {
            // devProxy strips the matched prefix; the target must carry it.
            target: process.env.NUXT_PUBLIC_API_BASE + '/api/v1',
            changeOrigin: true,
          },
        },
      }
    : {},
  runtimeConfig: {
    // Server-only. Nothing secret-bearing may go under `public`.
    public: {},
  },
  ...(isDemo
    ? {
        ssr: false,
        // Separate build dir and an empty server dir, as in apps/dj.
        buildDir: '.nuxt-demo',
        serverDir: '.demo-no-server',
        app: {
          baseURL: demoBaseURL,
          head: {
            meta: [{ name: 'robots', content: 'noindex' }],
            link: [{ rel: 'icon', href: `${demoBaseURL}favicon.ico` }],
            // Set by apps/site/public/404.html: restore the address before the router reads it.
            script: [{
              innerHTML: `try{var p=sessionStorage.getItem('klubhub-demo-path');sessionStorage.removeItem('klubhub-demo-path');if(p&&p.indexOf('${demoBaseURL}')===0)history.replaceState(null,'',p)}catch(e){}`,
              tagPosition: 'head' as const,
            }],
          },
        },
      }
    : {}),
})
