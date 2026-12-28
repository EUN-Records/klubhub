import { describe, expect, it } from 'vitest'
import { strayTap } from '../doorTap'

const first = { at: 1000, x: 100, y: 600 }
const tap = (at: number, x = 104, y = 596) => ({ at, x, y })

describe('strayTap', () => {
  it('drops a bounce, and counts a deliberate second tap', () => {
    expect(strayTap(null, first, 0)).toBe(false)
    expect(strayTap(first, tap(1100), 0)).toBe(true)
    expect(strayTap(first, tap(1200), 0)).toBe(false)
  })

  it('protects the button that appears under the finger, counted from the screen change', () => {
    expect(strayTap(first, tap(1300), 1020)).toBe(true)
    expect(strayTap(first, tap(1700), 1400)).toBe(true) // a slow phone changed late
    expect(strayTap(first, tap(1600), 1020)).toBe(false)
  })

  it('never blocks a tap somewhere else', () => {
    expect(strayTap(first, tap(1020, 300, 200), 1010)).toBe(false)
  })
})
