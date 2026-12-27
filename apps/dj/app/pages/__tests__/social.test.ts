import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { nextTick, onMounted } from 'vue'
import SocialPage from '../social.vue'
import { useSocialStore } from '../../stores/social'
import type { ScheduledPost, SocialAccount } from '../../types/social'

const confirmed = vi.fn<(message: string) => boolean>()

beforeEach(() => {
  setActivePinia(createPinia())
  confirmed.mockReset()
  for (const [name, value] of Object.entries({ confirm: confirmed, onMounted, nextTick, useHead: vi.fn(), useRoute: () => ({ query: {} }) })) vi.stubGlobal(name, value)
})
afterEach(() => vi.unstubAllGlobals())

async function clickDisconnect(posts: Partial<ScheduledPost>[]) {
  const store = useSocialStore()
  store.loadPosts = vi.fn() as never
  store.loadAccount = vi.fn() as never
  const disconnect = vi.fn()
  store.disconnectAccount = disconnect as never
  store.account = { id: 'acc', accountName: 'dj', status: 'connected' } as SocialAccount
  store.posts = posts as ScheduledPost[]
  const wrapper = mount(SocialPage, { global: { stubs: { SocialTabs: true } } })
  await wrapper.findAll('button').find(b => b.text() === 'DISCONNECT')!.trigger('click')
  await flushPromises()
  return disconnect
}

describe('social page: DISCONNECT', () => {
  it('asks first, with the number of posts that would stop', async () => {
    confirmed.mockReturnValue(false)
    const disconnect = await clickDisconnect([
      { id: '1', status: 'scheduled', accountId: 'acc' },
      { id: '2', status: 'scheduled', accountId: 'acc' },
      { id: '3', status: 'published', accountId: 'acc' },
      { id: '4', status: 'scheduled', accountId: 'other' },
    ])
    expect(confirmed.mock.calls[0]![0]).toContain('2 scheduled posts will become drafts')
    expect(disconnect).not.toHaveBeenCalled()
  })

  it('disconnects after a yes', async () => {
    confirmed.mockReturnValue(true)
    expect(await clickDisconnect([])).toHaveBeenCalledWith('acc')
  })
})
