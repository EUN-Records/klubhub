/**
 * In-browser API of the KlubHub Promoter demo (docs/DEMO.md): the dev mock
 * handlers under server/api/v1, routed by file name like Nitro does, with
 * their data kept in localStorage.
 */
import type { DemoRequest, DemoResponse } from '#kui/utils/demoFetch'
import { mockSession, mockState } from '../../server/api/v1/-mockDb'
import { sealedSpaces } from '../../server/api/v1/-mockSealed'
import type { DemoEvent, DemoHandler } from './h3'

export const STORAGE_KEY = 'klubhub-promoter-demo:v1'

// ---------------------------------------------------------------- routes
const files = import.meta.glob<DemoHandler>('../../server/api/v1/**/*.{get,post,put,delete}.ts', { eager: true, import: 'default' })

export const routes = Object.entries(files).map(([file, handler]) => {
  const [, path, method] = /server(\/api\/v1\/.+?)(?:\/index)?\.(get|post|put|delete)\.ts$/.exec(file)!
  const names: string[] = []
  const pattern = path!.replace(/\./g, '\\.').replace(/\[(\w+)\]/g, (_, name: string) => {
    names.push(name)
    return '([^/]+)'
  })
  // "~" sorts after letters, so fixed segments win over parameters.
  return { method: method!.toUpperCase(), names, handler, regex: new RegExp(`^${pattern}/?$`), rank: path!.replace(/\[/g, '~') }
}).sort((a, b) => (a.rank < b.rank ? -1 : 1))

// ---------------------------------------------------------------- saved state
const state: Record<string, unknown> = { ...mockState, sealedSpaces }

function snapshot(): string {
  return JSON.stringify(state, (_, v: unknown) => (v instanceof Map ? { $map: [...v] } : v))
}

/** Fills the mocks' own arrays, maps and objects in place, because the handlers hold references to them. */
function restore(json: string): void {
  const saved = JSON.parse(json, (_, v) => (v && Array.isArray(v.$map) ? new Map(v.$map) : v)) as Record<string, unknown>
  for (const [key, target] of Object.entries(state)) {
    const value = saved[key]
    if (Array.isArray(target) && Array.isArray(value)) {
      target.splice(0, target.length, ...value)
    } else if (target instanceof Map && value instanceof Map) {
      target.clear()
      for (const [k, v] of value) target.set(k, v)
    } else if (value && !Array.isArray(target) && !(target instanceof Map)) {
      Object.assign(target as object, value)
    }
  }
}

function save(): void {
  try {
    localStorage.setItem(STORAGE_KEY, snapshot())
  } catch {
    // Storage blocked or full: the demo keeps working in memory.
  }
}

/** The caller reloads the page, which seeds the sample data again. */
export function resetDemo(): void {
  try {
    localStorage.removeItem(STORAGE_KEY)
  } catch { /* storage blocked: nothing was saved */ }
}

export function loadDemo(): void {
  try {
    const saved = localStorage.getItem(STORAGE_KEY)
    if (saved) restore(saved)
  } catch {
    resetDemo()
  }
  // Every visit starts as an owner who just signed in with a second factor.
  Object.assign(mockSession, { mfa: true, authAt: Date.now() })
}

// ---------------------------------------------------------------- requests
export async function handle(req: DemoRequest): Promise<DemoResponse> {
  for (const route of routes) {
    const match = route.method === req.method ? route.regex.exec(req.path) : null
    if (!match) continue
    const event: DemoEvent = {
      body: req.body,
      query: Object.fromEntries(req.query),
      params: Object.fromEntries(route.names.map((name, i) => [name, decodeURIComponent(match[i + 1]!)])),
      status: 200,
      headers: {},
    }
    try {
      const body = await route.handler(event)
      if (req.method !== 'GET') save()
      if (typeof body === 'string') return { status: event.status, headers: event.headers, blob: new Blob([body]) }
      // Copied by toResponse's JSON.stringify, so stores never share objects with the mocks.
      return { status: event.status, headers: event.headers, body }
    } catch (e) {
      const { statusCode, data } = e as { statusCode?: number, data?: unknown }
      if (statusCode) return { status: statusCode, body: data }
      console.error(`[demo] ${req.method} ${req.path}`, e)
      return { status: 500, body: { error: 'internal' } }
    }
  }
  return { status: 404, body: { error: 'not_found' } }
}
