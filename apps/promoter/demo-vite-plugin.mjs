import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const path = (/** @type {string} */ p) => fileURLToPath(new URL(p, import.meta.url)).replaceAll('\\', '/')
const mocks = path('./server/api/v1/')
const h3 = path('./app/demo/h3.ts')
const node = path('./app/demo/node.ts')
const HELPERS = [
  'createError', 'defineEventHandler', 'getCookie', 'getHeader', 'getQuery', 'getRouterParam',
  'readBody', 'readMultipartFormData', 'setCookie', 'setHeader', 'setResponseStatus',
]

/**
 * Lets the browser demo (docs/DEMO.md) bundle the Nitro dev mocks: gives them
 * browser versions of their auto-imports, Buffer and node:crypto. Used only by
 * the NUXT_DEMO build and by vitest.
 *
 * @returns {import('vite').Plugin}
 */
export default function demoMocks() {
  if (!readdirSync(mocks).length) throw new Error(`No mock handlers in ${mocks}`)
  return {
    name: 'klubhub-demo-mocks',
    enforce: 'pre',
    transform(code, id) {
      if (!id.startsWith(mocks) || !id.endsWith('.ts') || id.includes('__tests__')) return
      return {
        // One line, so line numbers in errors stay right.
        code: `import { ${HELPERS.join(', ')} } from '${h3}';import { Buffer } from '${node}';${code.replace(/'node:crypto'/, `'${node}'`)}`,
        map: null,
      }
    },
  }
}
