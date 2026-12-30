// Browser-only /api/v1/releases API (Phase 6). Mirrors api/internal/release
// for what the release pages call. shortcut: no rename or reorder routes; add
// them when a page calls them.
import { uuid } from '../../../shared/finance-mock/rules'
import { RELEASE_FORMAT_LABELS, RELEASE_PLATFORM_LABELS, nextReleaseStatus, previousReleaseStatus } from '../../types/release'
import type { ChecklistItem, Deadline, PlatformLink, Release, ReleaseFormat, ReleasePlatform, ReleaseStatus } from '../../types/release'
import { daysFrom } from '../lib/util'
import type { DemoRouter } from '../router'
import { apiError, json, noContent, notFound } from '../router'
import type { DemoContext, DemoRequest, DemoResponse, DemoState, Handler } from '../types'

interface ReleasesData {
  releases: Release[]
  deadlines: Deadline[]
  /** The three below are absent in states saved before the detail page worked. */
  links?: PlatformLink[]
  checklist?: ChecklistItem[]
  template?: string[]
}
type ReleasesState = DemoState & { releases?: ReleasesData }

// DefaultChecklistLabels in api/internal/release/checklist.go.
const DEFAULT_STEPS = [
  'Single sent to promoters', 'Artwork final', 'Promo copies delivered',
  'Playlists pitched', 'Social posts scheduled', 'Release-day post',
]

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
function data(c: DemoContext): Required<ReleasesData> {
  const d = ((c.state as ReleasesState).releases ??= seedReleases(c.now()))
  d.links ??= []
  d.template ??= DEFAULT_STEPS
  d.checklist ??= d.releases.flatMap((rel) => steps(rel.id, DEFAULT_STEPS, c))
  return d as Required<ReleasesData>
}

const stamps = (c: DemoContext) => ({ created_at: c.now().toISOString(), updated_at: c.now().toISOString() })

const steps = (release_id: string, labels: string[], c: DemoContext): ChecklistItem[] =>
  labels.map((label, position) => ({ id: uuid(), release_id, position, label, done: false, ...stamps(c) }))

const byDateThenTitle = (a: Release, b: Release) => a.release_date.localeCompare(b.release_date) || a.title.localeCompare(b.title)
const byDueThenName = (a: Deadline, b: Deadline) => a.due_date.localeCompare(b.due_date) || a.name.localeCompare(b.name)

const isDay = (v: unknown): v is string =>
  typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) && !Number.isNaN(Date.parse(`${v}T00:00:00Z`))
const invalid = (message: string) => apiError(422, `release: invalid input\n${message}`)

type Fields = Pick<Release, 'title' | 'artists' | 'label' | 'distributor' | 'release_date' | 'format' | 'notes'>
type Body = Record<string, unknown>

/** The release fields of a create or edit: same checks, order and messages as the Go handler + service. */
function fields(b: Body): Fields | DemoResponse {
  const raw = (k: string) => (typeof b[k] === 'string' ? (b[k] as string) : '')
  const text = (k: string) => raw(k).trim()
  if (!isDay(b.release_date)) return apiError(422, 'release_date must be YYYY-MM-DD')
  if (!text('title')) return invalid('title is required')
  const format = (raw('format') || 'digital') as ReleaseFormat
  if (!Object.hasOwn(RELEASE_FORMAT_LABELS, format)) return invalid('format must be digital, vinyl or both')
  return {
    title: text('title'), artists: text('artists'), label: text('label'), distributor: text('distributor'),
    release_date: `${b.release_date}T00:00:00Z`, format, notes: raw('notes'),
  }
}

export function registerReleases(r: DemoRouter): void {
  const root = '/api/v1/releases'

  /** Answers 404 when the release in the path is gone, before the handler runs. */
  type OnRelease = (rel: Release, d: Required<ReleasesData>, req: Parameters<Handler>[0], c: DemoContext) => DemoResponse
  const on = (method: string, path: string, handler: OnRelease) =>
    r.on(method, `${root}/:id${path}`, (req, c) => {
      const d = data(c)
      const rel = d.releases.find((x) => x.id === req.params.id)
      return rel ? handler(rel, d, req, c) : notFound()
    })
  const jsonBody = (req: DemoRequest): Body | null =>
    req.body && typeof req.body === 'object' && !(req.body instanceof FormData) ? (req.body as Body) : null
  const badBody = () => apiError(400, 'invalid JSON body')

  r.on('GET', root, (_req, c) => json({ data: [...data(c).releases].sort(byDateThenTitle) }))

  r.on('POST', root, (req, c) => {
    const b = jsonBody(req)
    if (!b) return badBody()
    const f = fields(b)
    if ('status' in f) return f
    const d = data(c)
    const rel: Release = { id: uuid(), ...f, status: 'demo_sent', ...stamps(c) }
    d.releases.push(rel)
    d.checklist.push(...steps(rel.id, d.template, c))
    return json({ data: rel }, 201)
  })

  on('GET', '', (rel) => json({ data: rel }))

  on('PUT', '', (rel, _d, req, c) => {
    const b = jsonBody(req)
    if (!b) return badBody()
    const f = fields(b)
    if ('status' in f) return f
    return json({ data: Object.assign(rel, f, { updated_at: c.now().toISOString() }) })
  })

  on('DELETE', '', (rel, d) => {
    d.releases = d.releases.filter((x) => x !== rel)
    d.deadlines = d.deadlines.filter((x) => x.release_id !== rel.id)
    d.links = d.links.filter((x) => x.release_id !== rel.id)
    d.checklist = d.checklist.filter((x) => x.release_id !== rel.id)
    return noContent()
  })

  on('POST', '/transition', (rel, _d, req, c) => {
    const to = jsonBody(req)?.status as ReleaseStatus
    if (to !== rel.status) {
      const allowed = rel.status !== 'released' && [nextReleaseStatus(rel.status), previousReleaseStatus(rel.status)].includes(to)
      if (!allowed) return apiError(409, 'release: invalid status transition')
      Object.assign(rel, { status: to, updated_at: c.now().toISOString() })
    }
    return json({ data: rel })
  })

  on('GET', '/deadlines', (rel, d) => json({ data: d.deadlines.filter((x) => x.release_id === rel.id).sort(byDueThenName) }))

  on('POST', '/deadlines', (rel, d, req, c) => {
    const b = jsonBody(req)
    if (!b) return badBody()
    if (!isDay(b.due_date)) return apiError(422, 'due_date must be YYYY-MM-DD')
    const name = String(b.name ?? '').trim()
    if (!name) return invalid('deadline name is required')
    const deadline: Deadline = { id: uuid(), release_id: rel.id, name, due_date: `${b.due_date}T00:00:00Z`, completed: false, ...stamps(c) }
    d.deadlines.push(deadline)
    return json({ data: deadline }, 201)
  })

  on('POST', '/deadlines/:deadlineId/complete', (rel, d, req) => {
    const deadline = d.deadlines.find((x) => x.id === req.params.deadlineId && x.release_id === rel.id)
    if (!deadline) return notFound()
    deadline.completed = true
    return json({ data: deadline })
  })

  on('DELETE', '/deadlines/:deadlineId', (rel, d, req) => {
    const kept = d.deadlines.filter((x) => x.id !== req.params.deadlineId || x.release_id !== rel.id)
    if (kept.length === d.deadlines.length) return notFound()
    d.deadlines = kept
    return noContent()
  })

  on('GET', '/links', (rel, d) =>
    json({ data: d.links.filter((x) => x.release_id === rel.id).sort((x, y) => x.platform.localeCompare(y.platform)) }))

  on('POST', '/links', (rel, d, req, c) => {
    const b = jsonBody(req)
    if (!b) return badBody()
    const platform = b.platform as ReleasePlatform
    if (!Object.hasOwn(RELEASE_PLATFORM_LABELS, String(platform))) return invalid('unknown platform')
    const url = String(b.url ?? '').trim()
    if (!url) return invalid('url is required')
    if (!/^https?:\/\/[^/]/i.test(url)) return invalid('url must be an absolute http(s) URL')
    let link = d.links.find((x) => x.release_id === rel.id && x.platform === platform)
    if (link) Object.assign(link, { url, updated_at: c.now().toISOString() })
    else d.links.push(link = { id: uuid(), release_id: rel.id, platform, url, ...stamps(c) })
    return json({ data: link }, 201)
  })

  on('DELETE', '/links/:platform', (rel, d, req) => {
    const kept = d.links.filter((x) => x.platform !== req.params.platform || x.release_id !== rel.id)
    if (kept.length === d.links.length) return notFound()
    d.links = kept
    return noContent()
  })

  const checklistOf = (rel: Release, d: Required<ReleasesData>) =>
    d.checklist.filter((x) => x.release_id === rel.id).sort((x, y) => x.position - y.position)

  on('GET', '/checklist', (rel, d) => json({ data: checklistOf(rel, d) }))

  on('POST', '/checklist', (rel, d, req, c) => {
    const label = String(jsonBody(req)?.label ?? '').trim()
    if (!label) return invalid('checklist label is required')
    const item: ChecklistItem = { id: uuid(), release_id: rel.id, position: checklistOf(rel, d).length, label, done: false, ...stamps(c) }
    d.checklist.push(item)
    return json({ data: item }, 201)
  })

  on('POST', '/checklist/save-as-default', (rel, d) => {
    const labels = checklistOf(rel, d).map((x) => x.label)
    d.template = labels.length ? labels : DEFAULT_STEPS
    return noContent()
  })

  on('POST', '/checklist/:itemId/toggle', (rel, d, req) => {
    const item = d.checklist.find((x) => x.id === req.params.itemId && x.release_id === rel.id)
    if (!item) return notFound()
    item.done = jsonBody(req)?.done === true
    return json({ data: item })
  })

  on('DELETE', '/checklist/:itemId', (rel, d, req) => {
    const kept = d.checklist.filter((x) => x.id !== req.params.itemId || x.release_id !== rel.id)
    if (kept.length === d.checklist.length) return notFound()
    d.checklist = kept
    return noContent()
  })
}
