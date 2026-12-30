// /releases/[id]: editing and deleting a release (REL-01).
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import ReleasePage from '../releases/[id].vue'
import type { Release } from '../../types/release'

const release: Release = {
  id: 'r-1', title: 'Night Signal', artists: 'Ada, Juno', label: 'KlubHub', distributor: 'Self',
  release_date: '2026-12-11T00:00:00Z', format: 'both', notes: 'Two mixes', status: 'promo',
}

let api: Release[]
let fail: string | null
let calls: Array<{ method: string; url: string; body?: unknown }>
let wrapper: VueWrapper
const navigateTo = vi.fn()
const confirmed = vi.fn()

beforeEach(async () => {
  setActivePinia(createPinia())
  api = [{ ...release }]
  fail = null
  calls = []
  navigateTo.mockReset()
  confirmed.mockReset().mockReturnValue(true)
  vi.spyOn(console, 'error').mockReturnValue(undefined)
  vi.stubGlobal('useRoute', () => ({ params: { id: 'r-1' } }))
  vi.stubGlobal('navigateTo', navigateTo)
  vi.stubGlobal('confirm', confirmed)
  vi.stubGlobal('$fetch', vi.fn(async (url: string, o?: { method?: string; body?: object }) => {
    const method = o?.method ?? 'GET'
    calls.push({ method, url, body: o?.body })
    if (method === fail) throw new Error('boom')
    if (url === '/api/v1/releases') return { data: api }
    if (url !== '/api/v1/releases/r-1') return { data: [] }
    if (method === 'DELETE') { api = []; return { ok: true } }
    if (method === 'PUT') api = [{ ...api[0]!, ...o!.body }]
    return { data: api[0] }
  }))
  wrapper = mount(ReleasePage, { attachTo: document.body, global: { stubs: { teleport: true } } })
  await flushPromises()
})
afterEach(() => {
  wrapper.unmount()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})

const get = (id: string) => wrapper.get(`[data-testid="${id}"]`)
const formOpen = () => wrapper.find('[data-testid="release-form"]').exists()
const writes = () => calls.filter((c) => c.method !== 'GET')

describe('editing a release', () => {
  it('opens with every stored value, sends them all and shows the result', async () => {
    await get('release-edit').trigger('click')
    const value = (id: string) => (get(id).element as HTMLInputElement).value
    expect(['title', 'artists', 'label', 'distributor', 'date', 'format', 'notes'].map((f) => value(`release-${f}`)))
      .toEqual(['Night Signal', 'Ada, Juno', 'KlubHub', 'Self', '2026-12-11', 'both', 'Two mixes'])

    await get('release-title').setValue('Night Signal EP')
    await get('release-format').setValue('vinyl')
    await get('release-form').get('form').trigger('submit')
    await flushPromises()

    expect(writes()).toEqual([{
      method: 'PUT',
      url: '/api/v1/releases/r-1',
      body: {
        title: 'Night Signal EP', artists: 'Ada, Juno', label: 'KlubHub', distributor: 'Self',
        release_date: '2026-12-11', format: 'vinyl', notes: 'Two mixes',
      },
    }])
    expect(formOpen()).toBe(false)
    expect(wrapper.get('h1').text()).toBe('Night Signal EP')
    expect(confirmed).not.toHaveBeenCalled()
  })

  it('keeps the form and its text when the save fails', async () => {
    fail = 'PUT'
    await get('release-edit').trigger('click')
    await get('release-title').setValue('Renamed')
    await get('release-form').get('form').trigger('submit')
    await flushPromises()
    expect((get('release-title').element as HTMLInputElement).value).toBe('Renamed')
    expect(get('release-form').get('[role="alert"]').text()).toContain('Could not save')
    expect(wrapper.get('h1').text()).toBe('Night Signal')
  })

  it('asks before it drops unsaved text, and does not save without a title', async () => {
    await get('release-edit').trigger('click')
    await get('release-title').setValue('  ')
    await get('release-form').get('form').trigger('submit')
    expect(writes()).toEqual([])

    confirmed.mockReturnValue(false)
    await get('release-form').trigger('click')
    expect(formOpen()).toBe(true)
    confirmed.mockReturnValue(true)
    await get('release-form').trigger('click')
    expect(formOpen()).toBe(false)

    await get('release-edit').trigger('click')
    expect((get('release-title').element as HTMLInputElement).value).toBe('Night Signal')
  })
})

describe('deleting a release', () => {
  it('does nothing unless confirmed', async () => {
    confirmed.mockReturnValue(false)
    await get('release-delete').trigger('click')
    await flushPromises()
    expect(confirmed.mock.calls[0]![0]).toContain('Night Signal')
    expect(writes()).toEqual([])
    expect(navigateTo).not.toHaveBeenCalled()
  })

  it('deletes and returns to the list', async () => {
    await get('release-delete').trigger('click')
    await flushPromises()
    expect(writes()).toEqual([{ method: 'DELETE', url: '/api/v1/releases/r-1', body: undefined }])
    expect(navigateTo).toHaveBeenCalledWith('/releases')
  })

  it('stays on the release and says so when the delete fails', async () => {
    fail = 'DELETE'
    await get('release-delete').trigger('click')
    await flushPromises()
    expect(navigateTo).not.toHaveBeenCalled()
    expect(wrapper.text()).toContain('Failed to delete the release')
    expect(wrapper.get('h1').text()).toBe('Night Signal')
  })
})
