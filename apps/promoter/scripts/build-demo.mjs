/**
 * Builds the browser-only Promoter demo (docs/DEMO.md): `nuxt generate` with
 * NUXT_DEMO=1, then copies the static output to dist/demo/promoter. Build the
 * DJ demo first: it replaces dist/demo.
 *
 *   node apps/promoter/scripts/build-demo.mjs     (or: pnpm nx run @dev/promoter:build-demo)
 *
 * NUXT_APP_BASE_URL overrides the /demo/promoter/ base, DEMO_OUT_DIR the output folder.
 */
import { cpSync, existsSync, rmSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { spawnSync } from 'node:child_process'

const appRoot = join(dirname(fileURLToPath(import.meta.url)), '..')
const generated = join(appRoot, '.output-demo', 'public')
const out = resolve(appRoot, '..', '..', process.env.DEMO_OUT_DIR || 'dist/demo/promoter')

rmSync(join(appRoot, '.output-demo'), { recursive: true, force: true })
const result = spawnSync('pnpm', ['--config.verify-deps-before-run=false', 'exec', 'nuxt', 'generate'], {
  cwd: appRoot,
  env: { ...process.env, NUXT_DEMO: '1', NODE_ENV: 'production' },
  stdio: 'inherit',
})
if (result.error || result.status !== 0) {
  console.error(`[demo] nuxt generate failed${result.error ? `: ${result.error.message}` : ''}`)
  process.exit(result.status || 1)
}
for (const page of ['index.html', 'events/index.html', 'venues/index.html', 'guests/index.html', 'bookings/index.html']) {
  if (!existsSync(join(generated, page))) {
    console.error(`[demo] expected ${page} in ${generated}`)
    process.exit(1)
  }
}
rmSync(out, { recursive: true, force: true })
cpSync(generated, out, { recursive: true })
console.log(`[demo] Built browser-only Promoter demo: ${out}`)
