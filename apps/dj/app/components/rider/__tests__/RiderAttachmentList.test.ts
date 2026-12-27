import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import RiderAttachmentList from '../RiderAttachmentList.vue'

const day = 86_400_000
const gigs = [
  { id: 'next', date: new Date(Date.now() + 7 * day).toISOString() },
  { id: 'last', date: new Date(Date.now() - 7 * day).toISOString() },
]
let down = ''
const fetchMock = vi.fn(async (url: string) => {
  if (down && url.includes(down)) throw new Error('offline')
  if (url.startsWith('/api/v1/gigs')) return { data: gigs }
  return { data: url.includes('templates') ? [] : null }
})
const mountList = () => mount(RiderAttachmentList, {
  global: { stubs: { RiderAttachmentCard: { props: ['gig'], template: '<div class="card">{{ gig.id }}</div>' } } },
})
const cards = (w: ReturnType<typeof mountList>) => w.findAll('.card').map(c => c.text())

beforeEach(() => {
  setActivePinia(createPinia())
  vi.stubGlobal('$fetch', fetchMock)
  vi.spyOn(console, 'error').mockReturnValue(undefined)
  down = ''
})
afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks() })

describe('RiderAttachmentList', () => {
  it('lists past gigs next to upcoming ones', async () => {
    const w = mountList()
    await flushPromises()
    expect(cards(w)).toEqual(['next', 'last'])
    await w.get('[data-testid="rider-filter-past"]').trigger('click')
    expect(cards(w)).toEqual(['last'])
  })

  it('reports an outage and loads the gigs on RETRY', async () => {
    down = '/api/v1/gigs'
    const w = mountList()
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('Could not load gigs')
    expect(w.text()).not.toContain('No gigs match')

    down = ''
    await w.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(w.find('[role="alert"]').exists()).toBe(false)
    expect(cards(w)).toEqual(['next', 'last'])
  })

  it('says when one rider could not be loaded and still lists the gigs', async () => {
    down = '/by-gig/last'
    const w = mountList()
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('Some riders could not be loaded')
    expect(cards(w)).toEqual(['next', 'last'])
  })
})
