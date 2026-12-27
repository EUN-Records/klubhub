import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import GigStatsCards from '../GigStatsCards.vue'
import { useGigStore } from '../../../stores/gig'
import type { Gig } from '../../../types/gig'

describe('GigStatsCards', () => {
  it('shows one amount per currency', () => {
    setActivePinia(createPinia())
    const store = useGigStore()
    const date = `${new Date().getFullYear()}-03-01`
    store.loaded = true
    store.gigs = [
      { id: 'a', status: 'played', date, fee_amount: 1000, fee_currency: 'EUR' },
      { id: 'b', status: 'played', date, fee_amount: 500, fee_currency: 'USD' },
    ] as Gig[]
    const text = mount(GigStatsCards).text()
    expect(text).toContain('€1,000.00')
    expect(text).toContain('US$500.00')
    expect(text).not.toContain('1,500')
  })
})
