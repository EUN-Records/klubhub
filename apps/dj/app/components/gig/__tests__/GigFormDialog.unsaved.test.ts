// Closing a gig form with unsaved changes asks first.
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import GigFormDialog from '../GigFormDialog.vue'
import { useInvoiceStore } from '../../../stores/invoice'
import type { Gig } from '../../../types/gig'

const gig = {
  id: 'g1', date: '2026-09-15T00:00:00Z', venue: 'Klub', city: 'Berlin', country: 'DE', event_name: 'Night',
  fee_amount: 100, fee_currency: 'EUR', status: 'confirmed', payment_status: 'unpaid', updated_at: 'v1',
} as Gig
const confirmed = vi.fn<(message: string) => boolean>()
let wrapper: ReturnType<typeof mountForm>

function mountForm(current: Gig | null) {
  return mount(GigFormDialog, {
    props: { open: true, gig: current },
    global: { stubs: { teleport: true, transition: false, VenueAutocomplete: true, ContactAutocomplete: true, RiderAttachmentInlineCard: true, EntryReconciliationDialog: true } },
  })
}
const button = (text: string) => wrapper.findAll('button').find(b => b.text().startsWith(text))!
const closes = {
  Escape: () => wrapper.get('[role="dialog"]').trigger('keydown', { key: 'Escape' }),
  backdrop: () => wrapper.get('[role="dialog"]').trigger('click'),
  '✕': () => button('✕').trigger('click'),
  CANCEL: () => button('CANCEL').trigger('click'),
}

beforeEach(() => {
  setActivePinia(createPinia())
  vi.stubGlobal('$fetch', vi.fn().mockResolvedValue({ data: [] }))
  vi.stubGlobal('confirm', confirmed)
  confirmed.mockReset()
})
afterEach(() => { wrapper.unmount(); vi.unstubAllGlobals() })

describe('GigFormDialog with unsaved changes', () => {
  it.each(Object.entries(closes))('%s keeps the form open when the user goes back', async (_name, close) => {
    confirmed.mockReturnValue(false)
    wrapper = mountForm(null)
    await wrapper.get('input[type="date"]').setValue('2027-01-02')
    await close()
    expect(confirmed).toHaveBeenCalledOnce()
    expect(wrapper.emitted('update:open')).toBeUndefined()
    expect((wrapper.get('input[type="date"]').element as HTMLInputElement).value).toBe('2027-01-02')
  })

  it('closes when the user discards the changes', async () => {
    confirmed.mockReturnValue(true)
    wrapper = mountForm(gig)
    await wrapper.get('input[type="date"]').setValue('2027-01-02')
    await closes.CANCEL()
    expect(wrapper.emitted('update:open')).toEqual([[false]])
  })

  it.each([['new', null], ['existing', gig]])('closes an untouched %s gig without asking', async (_name, current) => {
    wrapper = mountForm(current)
    await flushPromises()
    await closes.Escape()
    expect(confirmed).not.toHaveBeenCalled()
    expect(wrapper.emitted('update:open')).toEqual([[false]])
  })

  it('does not leave for a new invoice when the user goes back', async () => {
    confirmed.mockReturnValue(false)
    wrapper = mountForm(gig)
    await flushPromises()
    const openCreate = vi.spyOn(useInvoiceStore(), 'openCreate')
    await wrapper.get('input[type="date"]').setValue('2027-01-02')
    await wrapper.get('.gig-invoice-btn').trigger('click')
    expect(confirmed).toHaveBeenCalledOnce()
    expect(openCreate).not.toHaveBeenCalled()
  })
})
