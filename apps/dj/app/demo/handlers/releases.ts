// Browser-only /api/v1/releases API (Phase 6). Mirrors api/internal/release
// for what the releases page calls: list, create, get, and deadlines per release.
// shortcut: no update/transition/links/checklist yet; add them when the
// release detail page (#103) calls them.
import { uuid } from '../../../shared/finance-mock/rules'
import type { Deadline, Release, ReleaseFormat } from '../../types/release'
import { daysFrom } from '../lib/util'
import type { DemoRouter } from '../router'
import { apiError, json, notFound } from '../router'
import type { DemoContext, DemoState } from '../types'

interface ReleasesData {
  releases: Release[]
  deadlines: Deadline[]
}
type ReleasesState = DemoState & { releases?: ReleasesData }

const FORMATS: ReleaseFormat[] = ['digital', 'vinyl', 'both']

/** Fictional seed, relative to the visitor's date like seed/gigs.ts. */
export function seedReleases(now: Date): ReleasesData {
  const stamp = daysFrom(now, -30, 12)
  const base = { artists: 'Sam Example', label: 'Example Records', distributor: 'Example Distribution', notes: '', created_at: stamp, updated_at: stamp }
  const releases: Release[] = [
    { ...base, id: '00000000-0000-4000-8000-000000000701', title: 'Night Shift EP', release_date: daysFrom(now, 21), format: 'vinyl', status: 'mastering' },
    { ...base, id: '00000000-0000-4000-8000-000000000702', title: 'Copper Lines', release_date: daysFrom(now, -5), format: 'digital', status: 'promo' },
    { ...base, id: '00000000-0000-4000-8000-000000000703', title: 'Late Bloom', release_date: daysFrom(now, -60), format: 'both', status: 'released' },
  ]
  const deadline = (id: string, release_id: string, name: string, days: number, completed: boolean): Deadline =>
    ({ id, release_id, name, due_date: daysFrom(now, days), completed, created_at: stamp, updated_at: stamp })
  return {
    releases,
    deadlines: [
      deadline('00000000-0000-4000-8000-000000000711', releases[0]!.id, 'Masters to the label', 3, false),
      deadline('00000000-0000-4000-8000-000000000712', releases[0]!.id, 'Final artwork', 10, false),
      deadline('00000000-0000-4000-8000-000000000713', releases[0]!.id, 'Promo mailout', 14, false),
      deadline('00000000-0000-4000-8000-000000000714', releases[1]!.id, 'Press release', -8, true),
    ],
  }
}

// Saved demo states predate releases; seed them lazily like outreach does.
// The backend persists after every non-GET request.
function data(c: DemoContext): ReleasesData {
  return ((c.state as ReleasesState).releases ??= seedReleases(c.now()))
}

const byDateThenTitle = (a: Release, b: Release) => a.release_date.localeCompare(b.release_date) || a.title.localeCompare(b.title)
const byDueThenName = (a: Deadline, b: Deadline) => a.due_date.localeCompare(b.due_date) || a.name.localeCompare(b.name)

export function registerReleases(r: DemoRouter): void {
  const root = '/api/v1/releases'
  r.on('GET', root, (_req, c) => json({ data: [...data(c).releases].sort(byDateThenTitle) }))

  r.on('POST', root, (req, c) => {
    if (!req.body || typeof req.body !== 'object' || req.body instanceof FormData) return apiError(400, 'invalid JSON body')
    const b = req.body as Record<string, unknown>
    const text = (k: string) => (typeof b[k] === 'string' ? (b[k] as string).trim() : '')
    const date = typeof b.release_date === 'string' ? b.release_date : ''
    // Same checks, order and messages as the Go handler + service.
    if (!/^\d{4}-\d{2}-\d{2}$/.test(date) || Number.isNaN(Date.parse(`${date}T00:00:00Z`))) return apiError(422, 'release_date must be YYYY-MM-DD')
    if (!text('title')) return apiError(422, 'release: invalid input\ntitle is required')
    const format = (text('format') || 'digital') as ReleaseFormat
    if (!FORMATS.includes(format)) return apiError(422, 'release: invalid input\nformat must be digital, vinyl or both')
    const stamp = c.now().toISOString()
    const rel: Release = {
      id: uuid(), title: text('title'), artists: text('artists'), label: text('label'), distributor: text('distributor'),
      release_date: `${date}T00:00:00Z`, format, notes: text('notes'), status: 'demo_sent', created_at: stamp, updated_at: stamp,
    }
    data(c).releases.push(rel)
    return json({ data: rel }, 201)
  })

  r.on('GET', `${root}/:id`, (req, c) => {
    const rel = data(c).releases.find((x) => x.id === req.params.id)
    return rel ? json({ data: rel }) : notFound()
  })

  r.on('GET', `${root}/:id/deadlines`, (req, c) => {
    const d = data(c)
    if (!d.releases.some((x) => x.id === req.params.id)) return notFound()
    return json({ data: d.deadlines.filter((x) => x.release_id === req.params.id).sort(byDueThenName) })
  })
}
