// @vitest-environment node
// The browser demo's in-page API (docs/DEMO.md): the dev mocks behind a fetch shim.
import { readdirSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { installDemoFetch } from '#kui/utils/demoFetch'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { EventDetail } from '~/types/event'
import { Buffer, createHash, pbkdf2Sync } from '../node'

// Stands in for localStorage; entries survive open(), like a reload.
const stored = new Map<string, string>()
const storage = {
  getItem: (k: string) => stored.get(k) ?? null,
  setItem: (k: string, v: string) => { stored.set(k, v) },
  removeItem: (k: string) => { stored.delete(k) },
}
let uninstall: () => void = () => undefined

/** A page load: fresh modules, whatever the browser had saved. */
async function open() {
  uninstall()
  vi.resetModules()
  const backend = await import('../backend')
  backend.loadDemo()
  uninstall = installDemoFetch(backend, { baseURL: '/demo/promoter/' })
  return backend
}

async function call<T = Record<string, unknown>>(path: string, method = 'GET', body?: unknown): Promise<{ status: number, body: T, res: Response }> {
  const res = await fetch(`/demo/promoter/api/v1${path}`, { method, body: body instanceof FormData ? body : body === undefined ? undefined : JSON.stringify(body) })
  const text = await res.clone().text()
  return { status: res.status, body: (res.headers.get('content-type')?.includes('json') ? JSON.parse(text) : text) as T, res }
}

beforeEach(async () => {
  stored.clear()
  vi.stubGlobal('localStorage', storage)
  await open()
})
afterEach(() => {
  uninstall()
  vi.unstubAllGlobals()
})

describe('promoter demo', () => {
  it('serves every mock route', async () => {
    const { routes } = await open()
    const files = readdirSync(fileURLToPath(new URL('../../../server/api/v1', import.meta.url)), { recursive: true, encoding: 'utf8' })
    expect(routes).toHaveLength(files.filter(f => /\.(get|post|put|delete)\.ts$/.test(f)).length)
    expect((await call('/nope')).status).toBe(404)
  })

  it('starts signed in as an owner with a second factor', async () => {
    expect((await call('/auth/me')).body).toMatchObject({ roles: ['owner'], mfa: true })
  })

  it('keeps created, edited and deleted data across a reload, until reset', async () => {
    const [seeded] = (await call<EventDetail[]>('/venues')).body
    const input = { title: 'Reload Night', starts_at: '2031-01-01T22:00:00Z', ends_at: '2031-01-02T06:00:00Z', venue_id: seeded!.id, timezone: 'Europe/Berlin' }
    const created = await call<EventDetail>('/events', 'POST', input)
    expect(created.status).toBe(201)
    const id = created.body.id
    expect((await call(`/events/${id}`, 'PUT', { version: created.body.version, event: { ...input, title: 'Reload Night 2' } })).status).toBe(200)
    expect((await call('/events/e-klubnacht/guests/g1', 'DELETE')).status).toBe(204)

    const { resetDemo } = await open()
    expect((await call(`/events/${id}`)).body).toMatchObject({ title: 'Reload Night 2' })
    expect(JSON.stringify((await call('/events/e-klubnacht/guests')).body)).not.toContain('Mara Weiss')

    resetDemo()
    await open()
    expect((await call(`/events/${id}`)).status).toBe(404)
    expect(JSON.stringify((await call('/events/e-klubnacht/guests')).body)).toContain('Mara Weiss')
  })

  it('keeps maps: an erased event stays erased and a PIN stays set', async () => {
    const until = new Date(Date.now() + 3_600_000).toISOString()
    expect((await call('/door/events/e-warehouse/pin', 'POST', { valid_until: until })).body.pin).toMatch(/^\d{6}$/)
    await open()
    expect((await call('/door/events/e-warehouse/pin')).body.staff).toMatchObject({ valid_until: until })
    expect((await call('/events/e-klubnacht-01/privacy')).body.purged_at).toBeTruthy()
  })

  it('answers errors in the API\'s shape', async () => {
    expect(await call('/events', 'POST', { title: '' })).toMatchObject({ status: 422, body: { error: 'invalid', field: 'title' } })
    expect(await call('/events/missing')).toMatchObject({ status: 404, body: { error: 'not_found' } })
  })

  it('serves CSV downloads and reads uploaded files', async () => {
    const csv = await call<string>('/audience/contacts/export.csv')
    expect(csv.res.headers.get('content-disposition')).toContain('audience.csv')
    expect(csv.body).toContain('Nadia Voss')

    const form = new FormData()
    form.set('preset', 'generic')
    form.set('mapping', JSON.stringify({ name: 'Guest', email: 'Mail', ticket_ref: 'Ticket', ticket_type: 'Type' }))
    form.set('file', new File(['Guest,Mail,Ticket,Type\nÅsa Demo,asa@example.org,T-1,Regular\n'], 'tickets.csv', { type: 'text/csv' }))
    const res = await call('/events/e-klubnacht/attendees/import', 'POST', form)
    expect(res.status, JSON.stringify(res.body)).toBe(200)
    expect(res.body).toMatchObject({ dry_run: true })
  })

  it('starts from the sample data when the saved copy is broken', async () => {
    stored.set('klubhub-promoter-demo:v1', '{broken')
    await open()
    expect((await call('/events/e-klubnacht')).status).toBe(200)
  })

  it('uses only example domains and invented names in the sample data', async () => {
    await call('/audience/segments', 'POST', { name: 'save', filter: {} })
    const text = stored.get('klubhub-promoter-demo:v1')!
    const domains = [...text.matchAll(/(?:@|https?:\/\/)([a-z0-9-]+(?:\.[a-z0-9-]+)+)/gi)].map(m => m[1]!)
    expect(domains.length).toBeGreaterThan(5)
    expect(domains.filter(d => !/(^|\.)example(\.(com|org|net))?$/.test(d))).toEqual([])
  })
})

describe('Node stand-ins', () => {
  it('match Node', async () => {
    const node = await import('node:crypto')
    const salt = Buffer.from('salt')
    expect(pbkdf2Sync('246810', salt, 1000, 32, 'sha256').toString('base64')).toBe(node.pbkdf2Sync('246810', 'salt', 1000, 32, 'sha256').toString('base64'))
    expect(createHash('sha256').update(salt).digest('hex')).toBe(node.createHash('sha256').update('salt').digest('hex'))
    expect(Buffer.from('c12').toString('base64url')).toBe(globalThis.Buffer.from('c12').toString('base64url'))
    expect(Buffer.from('YzEy', 'base64url').toString()).toBe('c12')
    expect(Buffer.alloc(3, 2)).toHaveLength(3)
  })
})
