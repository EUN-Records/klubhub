import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ReleaseChecklist from '../ReleaseChecklist.vue'
import ReleaseDeadlineList from '../ReleaseDeadlineList.vue'
import ReleaseLinkList from '../ReleaseLinkList.vue'
import type { ChecklistItem, Deadline } from '../../../types/release'

describe('release editors keep the draft until the save succeeds', () => {
  it('checklist: keeps the label when the save fails, clears it when it works', async () => {
    const onAdd = vi.fn().mockResolvedValueOnce(false).mockResolvedValueOnce(true)
    const w = mount(ReleaseChecklist, { props: { items: [], onAdd } })
    const input = w.get('[data-testid="checklist-label"]')
    await input.setValue('Artwork final')
    await w.get('[data-testid="checklist-add"]').trigger('click')
    await flushPromises()
    expect(onAdd).toHaveBeenCalledWith('Artwork final')
    expect((input.element as HTMLInputElement).value).toBe('Artwork final')
    await w.get('[data-testid="checklist-add"]').trigger('click')
    await flushPromises()
    expect((input.element as HTMLInputElement).value).toBe('')
  })

  it('checklist: keeps text typed while the save was pending', async () => {
    let finish!: (ok: boolean) => void
    const onAdd = vi.fn(() => new Promise<boolean>((r) => { finish = r }))
    const w = mount(ReleaseChecklist, { props: { items: [], onAdd } })
    const input = w.get('[data-testid="checklist-label"]')
    await input.setValue('First')
    await w.get('[data-testid="checklist-add"]').trigger('click')
    await input.setValue('Second')
    finish(true)
    await flushPromises()
    expect((input.element as HTMLInputElement).value).toBe('Second')
  })

  it('deadlines: keeps name and date when the save fails', async () => {
    const onAdd = vi.fn().mockResolvedValue(false)
    const w = mount(ReleaseDeadlineList, { props: { deadlines: [], onAdd } })
    await w.get('[data-testid="deadline-name"]').setValue('Artwork')
    await w.get('[data-testid="deadline-due"]').setValue('2027-01-10')
    await w.get('[data-testid="deadline-add"]').trigger('click')
    await flushPromises()
    expect(onAdd).toHaveBeenCalledWith('Artwork', '2027-01-10')
    expect((w.get('[data-testid="deadline-name"]').element as HTMLInputElement).value).toBe('Artwork')
  })

  it('links: keeps the URL when the save fails', async () => {
    const onSave = vi.fn().mockResolvedValue(false)
    const w = mount(ReleaseLinkList, { props: { links: [], onSave } })
    const input = w.get('[data-testid="link-url"]')
    await input.setValue('https://bandcamp.com/x')
    await w.get('[data-testid="link-save"]').trigger('click')
    await flushPromises()
    expect(onSave).toHaveBeenCalledWith('beatport', 'https://bandcamp.com/x')
    expect((input.element as HTMLInputElement).value).toBe('https://bandcamp.com/x')
  })
})

describe('completion buttons expose their state', () => {
  it('checklist steps carry aria-pressed', () => {
    const items: ChecklistItem[] = [
      { id: 'a', release_id: 'r', position: 0, label: 'Done one', done: true },
      { id: 'b', release_id: 'r', position: 1, label: 'Open one', done: false },
    ]
    const w = mount(ReleaseChecklist, { props: { items } })
    const pressed = w.findAll('button[aria-pressed]').map((b) => b.attributes('aria-pressed'))
    expect(pressed).toEqual(['true', 'false'])
  })

  it('a completed deadline is pressed and cannot be pressed again', () => {
    const deadlines: Deadline[] = [{ id: 'd', release_id: 'r', name: 'Master', due_date: '2027-01-01', completed: true }]
    const w = mount(ReleaseDeadlineList, { props: { deadlines } })
    const b = w.get('button[aria-pressed]')
    expect(b.attributes('aria-pressed')).toBe('true')
    expect(b.attributes('disabled')).toBeDefined()
  })
})
